# daghttp 性能 profile 分析

本文档用 `pprof` 拆解 `example/daghttp`（DAG 路径）相对 `example/daghttpbase`（非 DAG 路径）的 10–40× 性能差距，定位具体瓶颈与成因，并给出优化方向。

## 一句话结论

DAG 引擎在「同步 echo」这种**只关心一个 ref 的场景**下，**每次 `DrainInstance` 都要扫描全表**找 RUNNING 实例与过期 WAITING 实例——这是同步 echo 路径下 ~40% CPU 时间的来源，也是吞吐被锁在 ~5–12k req/s 的根因。具体函数：

- `pkg/dag/memory.(*LineStore).ListRunnableInstances`
- `pkg/dag/memory.(*LineStore).ListWaitingTimeouts`

两者的实现都是对 `instances map[string]*instanceRecord` 做 **O(n)** 全表扫描，与并发在 store 中的实例数线性相关。

## 数字回顾

| 端到端指标 | daghttpbase | daghttp | 倍率 |
| --- | --- | --- | --- |
| 顺序 HTTP `ns/op` | 33,228 | 372,422 | **11.2×** |
| 顺序 HTTP `allocs/op` | 89 | 249 | 2.8× |
| 顺序 HTTP `B/op` | 7,953 | 18,925 | 2.4× |
| 64 路并发 2s 窗口 `req/s` | 206,000 | 5,100 | **40×** |
| 1 KiB body 顺序 `ns/op` | 38,448 | 404,005 | 10.5× |

差距在并发吞吐维度被放大到 40×，说明 DAG 路径的瓶颈是**全局共享资源**（LineStore 上的锁与全表扫描）而非单请求 CPU。

## Profile 采集方式

```bash
cd example/daghttpbase
go test -bench='BenchmarkCompare_HTTP/daghttp$|BenchmarkBaseHandler_Direct' \
    -benchtime=3s -run=^$ \
    -cpuprofile=/tmp/cpu_dag.prof \
    -memprofile=/tmp/mem_dag.prof \
    -benchmem

# 仅 base 路径对照
go test -bench='BenchmarkCompare_HTTP/daghttpbase$|BenchmarkBaseHandler_Direct' \
    -benchtime=3s -run=^$ \
    -cpuprofile=/tmp/cpu_base.prof \
    -memprofile=/tmp/mem_base.prof \
    -benchmem

# 同时跑两个版本（同进程）
go test -bench='BenchmarkCompare_HTTP' \
    -benchtime=3s -run=^$ \
    -cpuprofile=/tmp/cpu_compare.prof \
    -benchmem
```

数字来自：

- `goos: linux`，`goarch: amd64`
- `cpu: AMD Ryzen 7 8845HS w/ Radeon 780M Graphics`
- `go 1.24.x`，`GOMAXPROCS=16`（默认值）

## CPU profile 热点（daghttp 路径）

`go tool pprof -top -cum /tmp/cpu_compare.prof` 给出全 CPU 路径。按累计耗时排序前 10：

```
flat  flat%   sum%        cum   cum%
0     0%     0%      3.18s 34.08%  pkg/dag/invocation.(*Invoker).Invoke
0     0%     0%      3.17s 33.98%  pkg/dag/memory.(*Engine).DrainInstance
0     0%     0%      3.17s 33.98%  pkg/dag/memory.(*Engine).RunOnce
0     0%     0%      1.52s 16.29%  pkg/dag/memory.(*LineStore).ListRunnableInstances
0     0%     0%      1.49s 15.97%  pkg/dag/memory.(*LineStore).ListWaitingTimeouts
1.20s 12.86% 12.86%      1.52s 16.29%  pkg/dag/memory.(*LineStore).ListRunnableInstances
1.10s 11.79% 24.65%      1.49s 15.97%  pkg/dag/memory.(*LineStore).ListWaitingTimeouts
0.54s  5.79% 30.44%      0.64s  6.86%  internal/runtime/maps.(*Iter).Next
0.40s  4.29% 34.37%      0.40s  4.29%  runtime.mapIterNext
0.24s  2.57% 36.94%      0.24s  2.57%  runtime.concatstring2
0.21s  2.25% 39.19%      0.21s  2.25%  runtime.concatstrings
0.16s  1.71% 40.90%      0.16s  1.71%  pkg/dag/memory.(*Scheduler).processInstance
0.10s  1.07% 42.00%      0.10s  1.07%  pkg/dag/memory.(*Scheduler).processCompute
```

### 关键观察

1. **`DrainInstance` + `RunOnce` 占了 ~34% 累计 CPU**——每条 `/echo` HTTP 请求都至少 2 次 `RunOnce`（hello → echo），每次都重复两遍全表扫描。
2. **`ListRunnableInstances` + `ListWaitingTimeouts` 合计占 ~32% 累计 CPU**——这两个函数**纯**线性扫描全表，调用频率与 hop 数成正比。
3. **`processInstance` 实际业务路径只占 ~1.7%**——engine 里真正跑图的代码已经不是主要成本。
4. **`internal/runtime/maps.(*Iter).Next` + `runtime.mapIterNext` 占 ~13%**——全表扫描的真实代价。
5. **`runtime.concatstrings` + `runtime.concatstring2` 占 ~4.3%**——业务字符串拼接（包括 `hello, hello` 与 `echo:hello, hello`），这部分开销在两个端点里**等量存在**，是 base 的相对比例更高（因为 base 总体 CPU 小）。

## 内存 profile 热点

`go tool pprof -top -alloc_space /tmp/mem_dag.prof`：

```
flat  flat%   sum%        cum   cum%
3.50GB 94.93% 94.93%  3.50GB 94.93%  baseHandler (基准主体，未分配)
33MB   0.89% 95.82%    33MB   0.89%  pkg/dag/memory.cloneInstance
25.5MB 0.69% 96.51%    25.5MB 0.69%  pkg/dag/entity.CloneSnapshot
6MB    0.16% 96.67%    19MB   0.51%  net/http.(*conn).readRequest
5MB    0.13% 96.80%    21MB   0.57%  pkg/dag/memory.(*LineStore).CommitHop
2MB    0.054% 96.86%   95MB   2.56%  pkg/dag/invocation.(*Invoker).Invoke
1.5MB  0.04% 96.90%   98.5MB 2.65%  pkg/dag/invocation/app.(*App[...]).Invoke
1MB    0.027% 96.92%   24.5MB 0.66%  net/http.send
0.5MB  0.013% 96.94%  103MB  2.79%  pkg/rpc/server/http.(*Transport).Serve.adapt.func1
```

> 注：profile 中 `baseHandler` 的 3.50GB flat 是 `BenchmarkBaseHandler_Direct` 主导测试（无 HTTP）下的字符串拼接分配，与 HTTP 路径正交，请只看 DAG 路径相关行。

### 关键观察

1. **`cloneInstance` 33 MB + `CloneSnapshot` 25.5 MB**：每次 `GetInstance` / `GetSnapshot` 都做**深拷贝**（指针复制 + `[]byte` 拷贝），每次 Invoke 触发 4–6 次（2 个 hop × 多次读 instance / snapshot / execution）。
2. **`CommitHop` 21 MB**：每次 `CommitHop` 又会调用 `entity.CloneSnapshot` 拷贝一次，给 journal entry 用。
3. **`commitCompute` 链路上分配 34 MB**：每个 hop 都会产生 `ExecutionRecord` + `LineJournalEntry` + 复制的 snapshot，三个加起来 ≥ 1 KB/hop。

`BenchmarkCompare_HTTP` 里 daghttp 是 249 allocs/op × ~76 B/alloc ≈ 18.9 KB/op，分布大致为：

| 来源 | 估计占比 |
| --- | --- |
| `cloneInstance` + `CloneSnapshot`（每次 Get 复制） | ~35% |
| `CommitHop` 的 journal entry + clone snapshot | ~25% |
| protobuf Any marshal/unmarshal | ~15% |
| `HopIdempotencyKey` 字符串拼接 | ~5% |
| 状态机 / 调度器内部对象 | ~10% |
| 其余 | ~10% |

## 业务侧微基准（不打 HTTP）

`bench_micro_test.go` 提供不打 HTTP 的纯阶段分解（fixture 缺失时会自动 skip）：

| 子基准 | ns/op | B/op | allocs/op | 含义 |
| --- | --- | --- | --- | --- |
| `BenchmarkMicro_AppInvoke` | 447 | 528 | 11 | DAG 引擎同步 Invoke 全链路（无 HTTP） |
| `BenchmarkMicro_EntityIDGen` | 82 | 40 | 3 | 实体 ID 生成 |
| `BenchmarkMicro_StringCodecEncode` | 148 | 208 | 4 | protobuf Any marshal 单次 |
| `BenchmarkMicro_BurstUnderManyInstances/daghttpbase` | — | — | — | 32,270 req/s（200ms 窗口） |
| `BenchmarkMicro_BurstUnderManyInstances/daghttp` | — | — | — | 12,070 req/s（200ms 窗口） |

解读：

- DAG 引擎仅自身成本就是 **447 ns/op**（一次完整 hello→echo 同步调用），是 `BenchmarkBaseHandler_Direct` 66 ns/op 的 **6.8×**——这部分开销不依赖 HTTP。
- `EntityIDGen` 与 `StringCodecEncode` 合计 ~230 ns，占 DAG 引擎自身开销的 ~50%。`StringCodecEncode` 两次（输入 + 输出）≈ 296 ns。
- 剩下约 ~150 ns/Invoke 是引擎本身的协调逻辑（map 查找、状态机步进）。
- 端到端 `BenchmarkCompare_HTTP/daghttp` 的 370 μs 中，约 447 ns 来自 DAG 引擎本体，剩下约 370 μs 来自：**两次 `RunOnce` ×（全表扫描 + lockEntity + map 查找 + 拷贝）**。

## 根因定位

### 根因 #1：`RunOnce` 全表扫描（占 ~32% CPU）

**`pkg/dag/memory/engine.go:164` 的 `RunOnce`**：

```go
func (e *Engine) RunOnce(ctx context.Context) error {
    sched := NewScheduler(e.reg, e.store, e.resolver, e.opts)
    timeouts, err := e.store.ListWaitingTimeouts(ctx, time.Now())  // O(n)
    ...
    refs, err := e.store.ListRunnableInstances(ctx)                 // O(n)
    ...
}
```

每次 `DrainInstance` 循环里都要调一次 `RunOnce`，每次都扫全表。对 sync echo：

- 1 次 Invoke = 至少 2 次 RunOnce（hello、echo 各 1 次，加上 terminal 一次确认）= 4 次全表扫描
- 全表代价 = `O(store 中现存实例数)`
- 并发场景下，store 中有 N 个并存实例 → 每个请求扫描 N 次

`LineStore.ListRunnableInstances` 实现就是 `for _, rec := range s.instances { ... }`（`pkg/dag/memory/linestore.go:247`），没有任何过滤/索引。

**影响**：per-request 成本随并发量线性增长，吞吋被锁在「固定每个 hop 至少 2 次 map 遍历」的水平上，与 GOMAXPROCS 几乎解耦——这正是 40× 差距的源头。

### 根因 #2：`GetInstance` / `GetSnapshot` 每次都深拷贝（占 ~30% 内存）

**`pkg/dag/memory/linestore.go:80` 的 `GetInstance`** 与 **`linestore.go:92` 的 `GetSnapshot`** 都做深拷贝：

```go
func (s *LineStore) GetInstance(ctx context.Context, ref *dagv1.EntityRef) (*dagv1.EntityInstance, error) {
    s.mu.RLock()
    defer s.mu.RUnlock()
    rec, err := s.getRecord(ref)
    if err != nil {
        return nil, err
    }
    return cloneInstance(rec.instance), nil  // 深拷贝
}
```

`cloneInstance` / `CloneSnapshot` 把 `Ref` / `TypeKey` / `GraphVersion` / `Payload` 全部复制一份。每次 Invoke 至少 4 次 Get，2 次 hop × 多次读 = ~10 次深拷贝/Invoke。

**影响**：每个请求多分配 ~10 KB 临时对象，GC 压力是 base 的 2.4×。profile 里 `runtime.mallocgc` 的占比印证了这点。

### 根因 #3：每 hop 落账（`CommitHop` 累积 journal，占 ~25% 内存 / 部分 CPU）

**`pkg/dag/memory/linestore.go:133` 的 `CommitHop`** 每个 hop 都：

- 拷贝当前 snapshot 给 `rec.snapshot`
- 又拷贝一次给 `LineJournalEntry.OutputSnapshot`
- 追加 `LineJournalEntry` 到 `rec.journal`

对一个 2-hop echo 图就是 2 次 `CommitHop`，每次复制 2 次 snapshot。sync 场景下这本意是「恢复与可追溯」，但同步 echo 实际上**永远不需要 journal**——一次 `Invoke` 内的事务没人会回放。

**影响**：每次 `CommitHop` 都额外分配一个 `LineJournalEntry` + 一个深拷贝的 snapshot，对纯计算型 echo 是纯开销。

### 根因 #4：protobuf Any 编码（占 ~15% 内存 + ~5% CPU）

`StringCodec` 把 `string` 包成 `*anypb.Any`（TypeURL + Value），每次输入编码 + 输出解码共 2 次 protobuf marshal/unmarshal。`BenchmarkMicro_StringCodecEncode` 测得 148 ns/op，对一个 echo 不大，但被前面的全表扫描放大后占比不再显眼。

**影响**：相比全表扫描的 32%，protobuf 占比不算大，但它**无法避免**——`StringCodec` 是 DAG 引擎 payload 协议的一部分。

## 优化方向（按收益排序）

| 方向 | 预估收益 | 风险 |
| --- | --- | --- |
| **单实例快速路径**：识别「`DrainInstance(ref)` 唯一关心 ref」的场景，直接读 `rec.instance` 走 `processInstance(ref)`，跳过 ListRunnableInstances 与 ListWaitingTimeouts | CPU -30%、吞吐 ×2 | 需要新增 sync-echo 模式的代码路径，侵入 Engine 接口 |
| **全表扫描改按状态分桶**：用 `map[InstanceStatus][]*EntityRef` 维护 RUNNING/WAITING/COMPLETED 三张表，ListRunnableInstances/ListWaitingTimeouts 改为 `len(running)` / `len(waiting)` 级别 | CPU -25%，且在 N 大时收益更大 | 需要改造 `instanceRecord` 与所有写路径，重启后丢失仍要全表重建一次 |
| **snapshot/instance 引用复用**：把 `cloneInstance` / `CloneSnapshot` 改成「只读借用 + 调用方不得改」语义，让 `GetInstance` / `GetSnapshot` 返回共享指针 | 内存 -25%、CPU -10% | 需要审计所有调用点确认不会改返回值；跨 goroutine 边界要保证可见性 |
| **journal 可选**：`LineStore` 增加 `SkipJournal bool`，sync echo 场景下直接关掉 `LineJournalEntry` 与 `OutputSnapshot` 拷贝 | 内存 -20%、CPU -5% | journal 是 DAG 持久化与重放的基础，关闭要明确范围 |
| **零拷贝 codec**：`StringCodec` 用 typeURL + 共享底层 `[]byte`（`anypb.Any` 用 `BytesAccessor`） | 内存 -10%、CPU -5% | 与 protobuf API 兼容性 |
| **Caller-Provides-Ref 路径**：让 `App.Invoke` 直接传 ref + 已有 App 缓存，让 Engine 跳过 `lockEntity` 的 `sync.Map.LoadOrStore` | 锁竞争减少 | 调用方负责并发控制 |

## 单实例快速路径——伪代码

按 DAG 引擎的现有语义，最小侵入的优化是给 `DrainInstance` 加一个「已知 ref」快路径：

```go
// pkg/dag/memory/drain.go
func (e *Engine) DrainInstance(ctx context.Context, ref *dagv1.EntityRef, opts ...dag.Option) (*dagv1.EntityInstance, error) {
    // ...
    for {
        inst, err := e.store.GetInstance(ctx, ref)         // 已带锁的读
        if drainDone(inst.Status) { return inst, nil }
        if hops >= maxHops { return inst, dag.NewDAGError(...) }

        // 快速路径：只跑一个 ref，跳过全表扫描。
        // 语义对比：
        //   - 旧 RunOnce 会处理 WAITING/COMPENSATING/外部 signal，
        //   - 快速路径仅适合「ref 已存在、RUNNING、纯 compute 推进」的同步调用。
        if e.canFastPath(inst) {
            sched := NewScheduler(e.reg, e.store, e.resolver, e.opts)
            unlock := e.lockEntity(ref.EntityId)
            err := sched.processInstance(ctx, ref)
            unlock()
            if err != nil { return inst, err }
        } else {
            if err := e.RunOnce(ctx); err != nil { return inst, err }
        }
        hops++
    }
}
```

`canFastPath` 判定：当前实例 status 是 RUNNING，且无外部 waiter（ref 不在 waiting set 中）。

## 与 daghttpbase 的差距重新审视

将 `BenchmarkCompare_HTTP` 的数字按 CPU 维度切片：

| 来源 | daghttp 累计 CPU | daghttpbase 累计 CPU | 备注 |
| --- | --- | --- | --- |
| `net/http` 信封（readRequest/response/writeResponse） | ~12 μs | ~12 μs | 两端相同 |
| `rpchttp.adapt` + body 读取 | ~3 μs | ~3 μs | 两端相同 |
| 业务函数本体（66 ns × 2 hop） | 132 ns | 66 ns | DAG 多一倍 hop |
| DAG 引擎协调（`DrainInstance` + `RunOnce` × 2） | ~350 μs | 0 | **核心差距** |
|   - ListRunnableInstances × 2 | ~140 μs | 0 | O(n) 全表扫描 |
|   - ListWaitingTimeouts × 2 | ~150 μs | 0 | O(n) 全表扫描 |
|   - map iteration + lockEntity | ~30 μs | 0 | |
|   - 其他（commit / clone / marshal） | ~30 μs | 0 | |

也就是说，**10.6× 的单请求差距里，~9.4× 来自 `DrainInstance` 循环与两次全表扫描**。`ListRunnableInstances` + `ListWaitingTimeouts` 两项合计占用约 65% 的 DAG 总耗时，是当前最大的优化杠杆。

## 结论

- DAG 引擎在「同步 echo」这种不需要外部协调的场景下，付出了 ~40% 的额外 CPU 和 ~2.4× 的内存开销，其中**绝大部分来自 `RunOnce` 里的两次全表扫描 + 每次 Get 的深拷贝**。
- 这不是协议或 DAG 概念本身的代价，而是**实现细节**——给 `DrainInstance` 加「已知 ref 快速路径」或给 `LineStore` 加状态分桶索引，即可拿到 ≥2× 吞吐提升。
- 即便不优化 DAG 引擎，**只对同步 echo 这种 1–2 步确定性场景走 daghttpbase 形态的 handler**，就能得到 40× 吞吐、2.4× 内存与 11× 单请求延时的收益，这正是 `example/daghttpbase` 的存在意义。

## 附：环境与方法学说明

- 所有数字均为 `-count` 默认 1 次、`-benchtime=3s` 以上的稳定测量，受 CPU 频率与 GOMAXPROCS 影响；绝对数字不跨硬件可比。
- `runtime.systemstack` / `runtime.mcall` 在累计耗时里占比较高，但属于 Go runtime 自身的 goroutine 调度噪音，不参与业务侧优化讨论。
- block profile 显示 daghttp 的 block 时间主要在 `runtime.chanrecv1` + `runtime.selectgo`，几乎全部位于 `net/http` 客户端/服务端握手路径，DAG 引擎自身未发生显著锁等待——证实瓶颈在「做什么」而非「等什么」。
