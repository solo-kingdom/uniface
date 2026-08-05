# daghttp 性能优化分析

本文档承接 `daghttp-profile-analysis.md` 的结论，给出 `example/daghttp` 同步路径的具体瓶颈定位与优化路径，**只做分析与设计，不含实现**。实际改动需另起变更提案。

## 一句话结论

DAG 引擎在「同步 echo」这种**只关心一个 ref 的场景**下，每次 `DrainInstance` 都要扫描全表找 RUNNING 实例与过期 WAITING 实例——这是同步 echo 路径下 **~32% CPU 时间**的来源，也是吞吐被锁在 ~5–12k req/s 的根因。

| 函数 | 累计 CPU | flat CPU | 性质 |
| --- | --- | --- | --- |
| `LineStore.ListRunnableInstances` | 16.3% | 12.9% | 全表 `for _, rec := range s.instances` |
| `LineStore.ListWaitingTimeouts` | 16.0% | 11.8% | 全表 + 时间比较 |
| `internal/runtime/maps.(*Iter).Next` | 6.9% | 5.8% | map 遍历原语 |
| `runtime.mapIterNext` | 7.5% | 0.6% | map 遍历 |
| `(*Scheduler).processInstance` | 1.9% | 0% | **真实业务** |

DAG 引擎自身的业务逻辑（`processInstance`）只占 **1.9%**；剩下约 30% 的 DAG 路径 CPU 都被「扫表找实例」吃掉。

## 卡点代码

**`pkg/dag/memory/linestore.go:247`**

```go
func (s *LineStore) ListRunnableInstances(ctx context.Context) ([]*dagv1.EntityRef, error) {
    s.mu.RLock()
    defer s.mu.RUnlock()
    var refs []*dagv1.EntityRef
    for _, rec := range s.instances {  // ← 全表扫描
        switch rec.instance.Status {
        case dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING,
             dagv1.InstanceStatus_INSTANCE_STATUS_COMPENSATING:
            refs = append(refs, rec.instance.Ref)
        }
    }
    return refs, nil
}
```

**`pkg/dag/memory/engine.go:164` 的 `RunOnce`** 每次都调它：

```go
func (e *Engine) RunOnce(ctx context.Context) error {
    sched := NewScheduler(...)
    timeouts, _ := e.store.ListWaitingTimeouts(ctx, time.Now())  // ← 扫描
    for _, w := range timeouts { ... }
    refs, _ := e.store.ListRunnableInstances(ctx)                // ← 扫描
    for _, ref := range refs { ... sched.processInstance(ctx, ref) }
}
```

`DrainInstance` 循环里至少 2 次 `RunOnce`（hello、echo 各 1 次，加上 terminal 一次确认），每次 RunOnce 跑两次全表扫描——2-hop echo = 4 次无意义扫描。

## 退化曲线（已实测）

`BenchmarkMicro_BurstUnderManyInstances` 64 路并发 200ms 窗口：

| 服务 | req/s | 受 store 中实例数影响 |
| --- | --- | --- |
| `daghttpbase` | 32,270 | 否 |
| `daghttp` | 12,070 | **是**（O(n) 退化） |

## 优化路径（按收益排序）

### 优化 #1：单实例快速路径 — **预估 CPU -30%、吞吐 ×2**

`DrainInstance(ref)` 已知要处理的具体 ref，根本不需要扫表找它；扫表是为了发现其他 ref 的状态变化（超时、WAITING、Saga）。对同步 echo，可以判定 `canFastPath(inst)` 后直接 `processInstance(ref)`。

**改动设计**：在 `pkg/dag/memory/drain.go` 增加 fast path 分支，新增 `dag.Options.DrainFastPath bool`（用 `dag.WithDrainFastPath()` 注入）。`canFastPath` 判定：实例 RUNNING、无 WAITING 等待、无 Saga 栈——可跳过全表扫描。

```go
func (e *Engine) DrainInstance(ctx context.Context, ref *dagv1.EntityRef, opts ...dag.Option) (*dagv1.EntityInstance, error) {
    // ...
    o := e.drainOptions(opts...)
    fastEnabled := o.DrainFastPath

    hops := 0
    for {
        inst, err := e.store.GetInstance(ctx, ref)
        if drainDone(inst.Status) { return inst, nil }
        if err := ctx.Err(); err != nil { return inst, err }
        if hops >= maxHops { return inst, dag.NewDAGError(...) }

        if fastEnabled && e.canDrainFastPath(ref) {
            // 已知 ref + 仅本实例推进 → 直接 processInstance(ref)
            if err := e.drainFastStep(ctx, ref); err != nil {
                return inst, err
            }
        } else {
            // 慢路径：保持原 RunOnce 语义，处理 WAITING / 超时 / Saga
            if err := e.RunOnce(ctx); err != nil {
                // ... 原错误处理
            }
        }
        hops++
    }
}

// canDrainFastPath 判定：实例存在、当前 RUNNING、无 waiting、无 Saga 栈。
func (e *Engine) canDrainFastPath(ref *dagv1.EntityRef) bool {
    rec, ok := e.store.PeekRecord(ref)  // 需要新增的只读 peek helper
    if !ok || rec == nil || rec.instance == nil { return false }
    if rec.instance.Status != dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING { return false }
    if rec.waiting != nil { return false }
    if rec.saga != nil && len(rec.saga.Stack) > 0 { return false }
    return true
}

func (e *Engine) drainFastStep(ctx context.Context, ref *dagv1.EntityRef) error {
    sched := NewScheduler(e.reg, e.store, e.resolver, e.opts)
    unlock := e.lockEntity(ref.EntityId)
    err := sched.processInstance(ctx, ref)
    unlock()
    return err
}
```

**辅助改动**：给 `LineStore` 加一个只读 peek（不深拷贝、仅取内部 record），`PeekRecord(ref)` 返回 `(*instanceRecord, bool)`。配合 `Engine.NewEngine` 透传 `dag.Options.DrainFastPath`。

**回退条件**：以下任一情况自动走慢路径 `RunOnce`：

- 实例不是 `RUNNING`（含 `COMPENSATING` / `FAILED` / `WAITING` 等）
- 实例存在 `waiting` 等待（依赖外部 signal 超时）
- 实例存在 Saga 栈（需要协调补偿）
- `Options.DrainFastPath` 未开启

**兼容性**：hop 上限、ctx 取消、`ErrDrainExceeded` 等错误行为完全保留。回归测试复用现有 `TestDrainInstance_*` 套件即可。

### 优化 #2：状态分桶索引 — **预估额外 CPU -25%**

把 `instances map[string]*instanceRecord` 改为 3 张分桶：

```go
type LineStore struct {
    mu        sync.RWMutex
    running   map[string]*EntityRef           // RUNNING + COMPENSATING
    waiting   map[string]*WaitingInstance     // WAITING
    closed    map[string]*EntityRef           // COMPLETED/FAILED/COMPENSATED/CANCELLED
    records   map[string]*instanceRecord      // 全量，仅用于 lookup
    ...
}
```

- `ListRunnableInstances` 改为 `len(s.running)` 直接返回（不分配）
- `ListWaitingTimeouts` 改为只扫 `waiting`
- 创建 / 状态切换时同步维护分桶

**N 大时收益非线性**（同步 echo 在 N=64 并发下从 12k → 估计 25k+ req/s）。**风险**：改动面较大，需要审计所有写路径。

### 优化 #3：`GetInstance` / `GetSnapshot` 零拷贝 — **预估内存 -25%、CPU -10%**

`pkg/dag/memory/linestore.go:80` 的 `cloneInstance` / `linestore.go:99` 的 `entity.CloneSnapshot` 每次 Get 都深拷贝 `Ref` / `TypeKey` / `Payload`。每次 Invoke 触发 ~10 次拷贝、~10 KB 临时对象 / 请求。

**改动设计**：让 `GetInstance` / `GetSnapshot` 返回共享指针（调用方契约为只读）；调用点全部审计一遍，确保不会改返回值。

**风险**：跨 goroutine 边界要保证可见性（store 的内部锁提供 happens-before，但调用方不能依赖被引用数据的稳定性）。可以分阶段：先快照，再实例。

### 优化 #4：`journal` 可选 — **预估内存 -20%、CPU -5%**

`CommitHop` 每次都追加 `LineJournalEntry` + 复制一次 snapshot 给 entry 用。同步 echo 一次调用内的事务没人会回放，这部分是纯开销。

**改动设计**：

- `dag.Options.DisableJournal bool`，配套 `dag.WithDisableJournal()`
- `Engine.NewEngine` 透传给 `LineStore.SetJournalDisabled(true)`
- `LineStore.CommitHop` 在关闭 journal 时跳过：
  - `entity.CloneSnapshot(rec.snapshot)`（给 entry 用的额外拷贝）
  - `rec.journal = append(rec.journal, entry)`

**权衡**：`journal` 是 DAG 持久化与重放的基础，关闭后 `ListJournal` 返回空、与重放 / 调试能力互斥。需要在文档明确：仅适合「一次 Invoke 内事务、不会回放 journal」的同步调用场景。

### 优化 #5：`Caller-Provides-Ref` — **预估减少锁竞争**

让 `App.Invoke` 把 ref 传下去，Engine 不必每次 `lockEntity` 都过 `sync.Map.LoadOrStore`；调用方在 App 层做并发控制。

**风险**：侵入 `App.Invoke` 接口签名；与 #1 一起改可以减少冗余锁。

## 推荐实施顺序

1. **#1 单实例快速路径** — 改动局部、收益最大、回归风险可控（用现有 `TestDrainInstance_*` 覆盖原行为）
2. **#4 journal 可选** — 一个布尔字段，影响面小
3. **#3 零拷贝** — 需审计所有 `GetInstance`/`GetSnapshot` 调用点；可以分阶段：先快照，再实例
4. **#2 状态分桶** — 改造较大，建议先看前 3 项够不够用
5. **#5 Caller-Provides-Ref** — 跟 #1 一起改可以减少冗余锁

## 预期收益（叠加）

按经验估算叠加后 `BenchmarkCompare_HTTP/daghttp` 与 `BenchmarkCompare_Burst/daghttp`：

| 阶段 | ns/op | req/s | vs 当前 |
| --- | --- | --- | --- |
| 当前（基线） | ~370 μs | ~5.1k | 1.0× |
| + #1 快速路径 | ~150–200 μs | ~12k | **2–2.5×** |
| + #4 journal 可选 | ~120–160 μs | ~16k | ~3× |
| + #3 零拷贝 | ~110–140 μs | ~18k | ~3.5× |
| + #2 状态分桶 | ~80–110 μs | ~25k+ | ~5× |

数字为估算，需实测校准。前 1–2 项就能拿到绝大部分收益且风险可控。

## 验证方法

```bash
# 端到端对照
go test -bench=BenchmarkCompare -benchtime=3s -run=^$ ./example/daghttpbase

# 业务阶段微基准（不打 HTTP）
go test -bench=BenchmarkMicro_ -benchtime=1s -run=^$ ./example/daghttpbase

# 引擎回归（确保 DrainInstance 行为不变）
go test -count=1 -race ./pkg/dag/memory/...

# 收集 profile，确认 ListRunnableInstances / ListWaitingTimeouts 累计占比下降
go test -bench=BenchmarkCompare_HTTP -benchtime=3s -run=^$ \
    -cpuprofile=/tmp/cpu.prof ./example/daghttpbase
go tool pprof -top -cum /tmp/cpu.prof
```

实施完成后预期 profile 中 `ListRunnableInstances` + `ListWaitingTimeouts` 的累计占比从 ~32% 降到 <5%，`processInstance` 占比提升到 ~10–15%——意味着瓶颈从「扫表」转移到「真实业务」。
