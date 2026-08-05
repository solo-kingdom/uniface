# 基准对照笔记（任务 7.4）

环境：linux amd64，i7-9750H，`go test -benchtime=200ms ./example/daghttpbase/`

| 基准 | daghttpbase | daghttp（本变更后） | 方向 |
|------|-------------|---------------------|------|
| `BenchmarkCompare_HTTP` | 75µs/op | 91µs/op | 顺序仍有引擎开销，未设绝对门槛 |
| `BenchmarkCompare_Parallel` | 17µs/op | 55µs/op | 并发约 3× 差距（远好于变更前 ~40× 量级叙述） |
| `BenchmarkMicro_BurstUnderManyInstances` | 16025 req/s | 12685 req/s | 并发 burst 接近对照；Forget 默认开避免 store 累积 |
| `BenchmarkMicro_AppInvoke` | — | 1439 ns/op | 同步 Invoke 微基准 |

正确性验收：`TestInvoke_BurstNoStoreGrowth`（50 次 Invoke 后 `InstanceCount==0`）。

可选 7.5：Drain 热路径已不再调用 `ListRunnableInstances`（见 `drain.go`），无需 profile 即可确认扫表离开同步路径。
