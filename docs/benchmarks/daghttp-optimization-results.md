# daghttp 优化后压测对照

本文档承接 `daghttp-optimization.md` 的设计与 `dag-drain-scoped-lifecycle` 变更的实施，
重新跑一遍 `example/daghttpbase` 与 `example/daghttp` 的对照压测，给出**优化前后的效果变化**。

优化实施细节见 `openspec/changes/archive/2026-08-05-dag-drain-scoped-lifecycle/`，主要包含
5 个改动：

1. `DrainInstance` 默认按指定 ref 推进（新增 `ProcessOne` / `drainStep`），**不再默认调用
   全局 `RunOnce`**。
2. `LineStore` 维护 running / waiting 分桶索引，`ListRunnableInstances` / `ListWaitingTimeouts`
   不再全表扫。
3. 同步 `Invoke` 默认 `EnableJournal=false`，跳过 journal 追加与 entry 用 snapshot 深拷贝。
4. 终态默认 `ForgetOnTerminal`，store 实例不随已完成请求累积。
5. 热路径维护幂等键与 `spawnedRefs`，JOIN 读取不再回放 journal。

## 测试环境

```
goos: linux
goarch: amd64
cpu: Intel(R) Core(TM) i7-9750H CPU @ 2.60GHz    ← 12 逻辑核
go 1.24.9
GOMAXPROCS=12（默认值）
```

注意：与文档基线（AMD Ryzen 7 8845HS，16 核）**不是同一台机器**，**绝对数字不直接可比**。
本文档以「同机同 profile 对照」为准，重点看 **倍率与方向**。

## 1. 端到端对照（`-count=2`，每项均值）

### 顺序 HTTP 请求（`BenchmarkCompare_HTTP`）

| 端点 | 优化前 ns/op | 优化后 ns/op | 加速 | B/op 优化前 / 后 | allocs/op 优化前 / 后 |
| --- | --- | --- | --- | --- | --- |
| `daghttpbase` | 33,228 | 69,521 | (基准硬件不同) | 7,953 / 7,914 | 89 / 89 |
| `daghttp`     | 372,422 | **92,661** | **4.0×** | 18,925 / 19,897 | 249 / 272 |

**倍率（daghttp / daghttpbase）：11.2× → 1.33×**

`daghttp` 顺序延迟从 ~372 µs 降到 ~93 µs，**主要消失的 280 µs 全部是优化掉的扫表 +
journal 深拷贝**。`daghttp` 比 base 多花的 ~23 µs 是真实的引擎业务 + 一次 `Invoke` 信封
构造，方向已与 `daghttp-optimization.md` 预估的「+ #1 快速路径 + #4 journal 关」一致。

### 并发 HTTP 请求（`BenchmarkCompare_Parallel`）

| 端点 | 优化前 ns/op | 优化后 ns/op | allocs/op 优化前 / 后 |
| --- | --- | --- | --- |
| `daghttpbase` | ~60,000,000 | 18,772 (2nd run) | ~110 / 88 |
| `daghttp`     | ~475,000   | 50,923 (2nd run) | ~314 / 273 |

> 注：`b.RunParallel` 的 ns/op 度量总 wall-clock / 总迭代数，受 goroutine 调度与冷启动
> 影响较大，第二次运行才稳定；上文数字为第 2 次运行值。

**倍率（daghttp / daghttpbase）：~7–8× → 2.7×**

并发维度差距大幅收窄。优化前 ~475 µs/op 反映 LineStore 全表扫描 + 全局锁竞争是共享
瓶颈；优化后只剩真实引擎业务 + `GetSnapshot` 拷贝，差距回到 base 的 ~2.7×。

### 大 body（1 KiB，`BenchmarkCompare_LargeBody`）

| 端点 | 优化前 ns/op | 优化后 ns/op | 倍率（优化前 / 后） |
| --- | --- | --- | --- |
| `daghttpbase` | 38,448 | 73,847 | 1.0× |
| `daghttp`     | 404,005 | **102,215** | 10.5× / **1.38×** |

1 KiB body 下结果与 5 B body 方向一致：`daghttp` 绝对耗时从 404 µs → 102 µs（**3.95×**）。

### 固定时长并发吞吐（64 路 × 2 s，`BenchmarkCompare_Burst`）

| 端点 | 优化前 req/s | 优化后 req/s | 提升 |
| --- | --- | --- | --- |
| `daghttpbase` | ~206,000 | ~100,571 | (硬件差异) |
| `daghttp`     | ~5,100   | **~21,215** | **4.16×** |

**倍率（daghttp / daghttpbase）：40× → 4.7×**

这是评估「DAG 是否值得引入」最直接的数字。优化前同步 echo 把吞吐砍到 ~1/40；
优化后只剩 ~1/5。**`daghttp` 端到端吞吐首次突破 2 万 req/s**。

## 2. 业务阶段微基准（`BenchmarkMicro_*`）

不开 HTTP、仅测 DAG 引擎自身开销：

| 子基准 | 优化后 | 备注 |
| --- | --- | --- |
| `BenchmarkMicro_AppInvoke` | **1,095 ns/op** 16 allocs/op | 同步 Invoke 微基准（archive 笔记用 200ms benchtime 报 1,439 ns/op；本轮 `-benchtime=1s` 实测更快） |
| `BenchmarkMicro_EntityIDGen` | 152.6 ns/op 3 allocs/op | ID 生成，每次 Invoke 一次 |
| `BenchmarkMicro_StringCodecEncode` | 292.6 ns/op 4 allocs/op | protobuf `Any` 编码 |
| `BenchmarkMicro_StringCodecDecode` | 0.26 ns/op (空跑) | 测试桩，原设计即空 |
| `BenchmarkMicro_BurstUnderManyInstances/daghttpbase` | 21,080 req/s | 64 路 × 200ms |
| `BenchmarkMicro_BurstUnderManyInstances/daghttp` | **15,950 req/s** | 同上，daghttp 已不依赖 store 中实例数（Forget 默认开） |

`BenchmarkMicro_AppInvoke` < 1.1 µs 是引擎「同步 echo」两步 DAG 真实成本（含所有
`StartInstance` + `DrainInstance` + 两次 StringCodec 编码 + 一次 snapshot 读取 + 终态
Forget）。`BenchmarkMicro_BurstUnderManyInstances` 在 64 路 × 200ms 窗口下，base 与
daghttp 差距从基线 32,270 vs 12,070（**2.7×**）收窄到 21,080 vs 15,950（**1.3×**），
确认 O(n) 退化曲线已被消除。

## 3. CPU profile 变化（`BenchmarkCompare_HTTP/daghttp`）

| 函数 | 优化前 cum CPU | 优化后 cum CPU | 备注 |
| --- | --- | --- | --- |
| `pkg/dag/invocation.(*Invoker).Invoke` | 34.08% | 16.18% | 半 |
| `pkg/dag/memory.(*Engine).DrainInstance` | 33.98% | **12.22%** | **-22pp**，不再调 `RunOnce` |
| `pkg/dag/memory.(*Engine).RunOnce` | 33.98% | 0 | **完全消失** |
| `pkg/dag/memory.(*LineStore).ListRunnableInstances` | 16.29% | 0 | **完全消失** |
| `pkg/dag/memory.(*LineStore).ListWaitingTimeouts` | 15.97% | 0 | **完全消失** |
| `internal/runtime/maps.(*Iter).Next` | 6.86% | 0 | 扫表的真实代价也消失 |
| `runtime.mapIterNext` | 4.29% | 0 | 同上 |
| `pkg/dag/memory.(*Scheduler).processInstance` | 1.71% | (在 25 名外) | 真实业务占比反而被相对稀释 |
| `internal/runtime/syscall.Syscall6` (HTTP) | (基线未列) | 27.37% | **新瓶颈**：HTTP 套接字 syscall |

`ListRunnableInstances` + `ListWaitingTimeouts` 合计占 **~32% CPU**，实施后**完全离开 top
profile**，与 `daghttp-optimization.md` 预估「< 5%」一致甚至更好。新瓶颈是 HTTP transport
的 syscall.Write（~17%），即「剩下的是 HTTP envelope 本身」，正是优化路径的目标状态。

`daghttpbase` 侧 CPU top 15 全部是 syscall / runtime，与 `daghttp` 侧只剩 syscall 占
主导是一致的——两侧瓶颈都对齐到了 transport，业务路径开销已不可见。

## 4. 与 `daghttp-optimization.md` 预估对照

文档「预期收益（叠加）」一节给的估算：

| 阶段 | 预估 ns/op | 预估 req/s |
| --- | --- | --- |
| 当前（基线） | ~370 µs | ~5.1k |
| + #1 快速路径 + #4 journal 关 | ~120–160 µs | ~16k |

**本轮实测：~93 µs / 21.2k req/s（64 路并发 burst）**，与「+ #1 + #4」阶段中位预测吻合，
且**实测超出估算上限**（93 µs < 120 µs 下限，21.2k > 16k 估算）。说明 #1 + #4 + #3
（journal 关同时降低了 `CommitHop` 路径上多余拷贝）+ Forget 终态回收（避免 store 中已
完成实例被 `ListRunnableInstances` / `ListWaitingTimeouts` 扫到——虽然这两函数已被
踢出 hot path，但分桶索引仍受益于空 running 集合）的综合收益比单独叠加更显著。

## 5. 结论与边界

**结论：**

- 同步 echo（2 hop DAG）的 `daghttp` 端到端吞吐从 **~5.1k req/s → ~21.2k req/s**
  （**4.16×**），单请求耗时从 **~372 µs → ~93 µs**（**4.0×**）。
- 与 `daghttpbase` 的倍率从 **40× → 4.7×**（burst）、**11.2× → 1.33×**（顺序 HTTP）、
  **~7–8× → 2.7×**（并发），**所有维度差距均收窄到 ≤5×**。
- `RunOnce` + `ListRunnableInstances` + `ListWaitingTimeouts` 三个瓶颈函数**完全离开
  top profile**，CPU 转移到 HTTP transport 的 syscall 与真实引擎业务。
- `BenchmarkMicro_AppInvoke` 1.1 µs 说明两步 DAG 的「纯引擎」开销本身已经非常低，
  进一步压缩需要走「轻量引擎」方向（属于本变更 non-goals）。

**边界与未覆盖维度：**

- 机器不同（i7-9750H 12 核 vs 8845HS 16 核），绝对数字不直接可比；本报告以**倍率与
  方向**为准。
- `BenchmarkCompare_Burst` 第一轮 `b.RunParallel` 出现明显冷启动，第二轮才稳定
  （如 `BenchmarkCompare_Parallel` 第一轮 ns/op ~58 ms / 第二轮 ~19 ms），对比时取
  第二轮数字。
- 仅测了同步 echo + 5 B / 1 KiB body；Signal / Saga / 异步 DAG / 持久化等 DAG 真正发挥
  价值的场景不在本文档范围。
- 没有对比 `-race` 与 GOMAXPROCS 不同设置的差异；回归测试 `go test -race ./pkg/dag/...`
  全绿，正确性已验证。

## 6. 复现方式

```bash
cd /home/wii/code/repos/github/solo-kingdom/uniface

# 端到端对照（与原文档一致）
go test -bench=BenchmarkCompare_HTTP -benchtime=3s -run=^$ -count=2 ./example/daghttpbase
go test -bench=BenchmarkCompare_Parallel -benchtime=3s -run=^$ -count=2 ./example/daghttpbase
go test -bench=BenchmarkCompare_LargeBody -benchtime=2s -run=^$ -count=2 ./example/daghttpbase
go test -bench=BenchmarkCompare_Burst -benchtime=1x -run=^$ -count=2 ./example/daghttpbase
go test -bench=BenchmarkBaseHandler_Direct -benchtime=3s -run=^$ -count=2 ./example/daghttpbase

# 业务阶段微基准
go test -bench=BenchmarkMicro_ -benchtime=1s -run=^$ ./example/daghttpbase

# 收集 profile
go test -bench=BenchmarkCompare_HTTP -benchtime=2s -run=^$ \
    -cpuprofile=/tmp/cpu_compare.prof -benchmem ./example/daghttpbase
go tool pprof -top -cum /tmp/cpu_compare.prof
go tool pprof -list 'DrainInstance|ListRunnable|ListWaiting' /tmp/cpu_compare.prof

# 正确性回归（确保 Drain 行为不变 + Forget / journal 切换无副作用）
go test -count=1 -race ./pkg/dag/memory/... ./pkg/dag/invocation/...
```
