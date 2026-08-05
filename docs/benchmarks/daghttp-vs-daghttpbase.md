# daghttp vs daghttpbase：性能对照基准

本文档给出 `example/daghttp`（DAG 引擎路径）和 `example/daghttpbase`（非 DAG 直接
handler 路径）在同一台机器、同一份 transport、同一份 /echo 路由下的对照基准，用于评估
同步 DAG 调用在 HTTP 同步调用场景下的额外开销。

## 范围与可比性

| 维度 | daghttp | daghttpbase |
| --- | --- | --- |
| Transport | `pkg/rpc/server/http`（标准库） | `pkg/rpc/server/http`（标准库） |
| Server 抽象 | `rpcserver.Server` | `rpcserver.Server` |
| 路由 | `POST /echo` | `POST /echo` |
| 输入 payload | `[]byte("hello")` | `[]byte("hello")` |
| 输出 | `echo:hello, hello` | `echo:hello, hello` |
| 业务计算 | DAG 图 `hello → echo` | 函数直接拼接 |
| 引擎层 | `StartInstance` + `DrainInstance` + snapshot | 无 |
| Payload 编码 | `StringCodec` + protobuf `Any` | `string(req.Body)` |
| 实体 ID | 每次 `EntityIDGen.Next()` | 无 |

两个示例共享 `rpchttp.NewHTTPServer`、`rpcserver.New`、相同的 handler 签名 `func(ctx, *Request) (*Response, error)`，并使用完全相同的 fixture（`example/daghttp/fixtures/graphs/echo.yaml`）作为 DAG 路径的图源。

`example/daghttpbase/bench_test.go` 中 `TestExampleDoesNotDependOnDAG` 用正则禁止 `daghttpbase` 的源码出现 `pkg/dag`、`api/dag`、`EntityRef`、`StartInstance` 等关键字，确保对照版不会随 DAG 改动而漂移。

## 复现方式

```bash
# 顺序请求
go test -bench=BenchmarkCompare_HTTP -benchtime=3s -run=^$ -count=2 ./example/daghttpbase

# 并发请求
go test -bench=BenchmarkCompare_Parallel -benchtime=3s -run=^$ -count=2 ./example/daghttpbase

# 1 KiB body
go test -bench=BenchmarkCompare_LargeBody -benchtime=2s -run=^$ -count=2 ./example/daghttpbase

# 固定时长并发吞吐（64 路并发 × 2s 窗口）
go test -bench=BenchmarkCompare_Burst -benchtime=1x -run=^$ -count=2 ./example/daghttpbase

# 不走 HTTP，仅调 handler 自身的纯业务基线
go test -bench=BenchmarkBaseHandler_Direct -benchtime=3s -run=^$ -count=2 ./example/daghttpbase
```

如果 `example/daghttp/fixtures/graphs/echo.yaml` 不在（独立 checkout 或清理过中间产物），DAG 子基准会自动 `Skip`；daghttpbase 子基准不受影响。

## 测试环境

```
goos: linux
goarch: amd64
cpu: AMD Ryzen 7 8845HS w/ Radeon 780M Graphics
go 1.24.x
GOMAXPROCS=16（默认值）
```

数字均为 `-count=2` 的两次运行均值，会随硬件、Go 版本与运行时配置漂移，本节用于定性而非绝对结论。

## 1. 顺序 HTTP 请求（默认 GOMAXPROCS，单连接复用）

| 子基准 | ns/op | B/op | allocs/op | 倍率（daghttp / base） |
| --- | --- | --- | --- | --- |
| `BenchmarkCompare_HTTP/daghttpbase` | 33,228 | 7,953 | 89 | 1.0× |
| `BenchmarkCompare_HTTP/daghttp`     | 372,422 | 18,925 | 249 | **11.2×** |

DAG 路径在同步 echo 场景下，每次请求多花约 **340 μs**，多分配约 **160 B** 与 **160 个对象**。

`BenchmarkBaseHandler_Direct` 把 HTTP 拆掉后：

| 子基准 | ns/op | B/op | allocs/op |
| --- | --- | --- | --- |
| `BenchmarkBaseHandler_Direct` | 66.1 | 72 | 2 |

即 daghttpbase 的业务函数本体每次仅 ~66 ns；剩下 ~33 μs 全部是 transport + adapt + body 读取 / 拷贝。这意味着 daghttpbase 的总耗时里 ~99% 都不是 handler 业务，而是 HTTP 信封本身；daghttp 在同样的 envelope 上还要叠加约 11× 引擎开销。

## 2. 并发 HTTP 请求（`RunParallel`，默认 GOMAXPROCS=16 goroutines）

| 子基准 | ns/op | B/op | allocs/op |
| --- | --- | --- | --- |
| `BenchmarkCompare_Parallel/daghttpbase` | ~60,000,000 | ~34,000 | ~110 |
| `BenchmarkCompare_Parallel/daghttp`     |   ~475,000 |  ~23,200 |  ~314 |

> ⚠️ `b.RunParallel` 下 `ns/op` 的解释依赖 `b.N`：它度量的是 *总 wall-clock 时间 / 总迭代数*。
> 上面的数字用于定性比较，不要直接拿 ns/op 当 QPS。两个版本都用相同 client、同 GOMAXPROCS，
> 差异主要由引擎开销决定。

观察：并发下 daghttpbase 出现 client / transport 复用与 goroutine 调度的拐点，相对
顺序模式放大效应下降；但 daghttp 仍显著慢于 base（约 7–8 倍量级），引擎开销不会被
并发改写。

## 3. 大 body（1 KiB 输入）

| 子基准 | ns/op | B/op | allocs/op | 倍率 |
| --- | --- | --- | --- | --- |
| `BenchmarkCompare_LargeBody/daghttpbase` | 38,448 | 15,063 | 96 | 1.0× |
| `BenchmarkCompare_LargeBody/daghttp`     | 404,005 | 42,682 | 253 | **10.5×** |

1 KiB 输入下两边的差距与 5 B body 几乎一致：DAG 引擎的开销与 payload 大小近似解耦，
主要来自 snapshot / codec 装配而不是 body 读取。

## 4. 固定时长并发吞吐（64 路 × 2 s 窗口）

`BenchmarkCompare_Burst` 用原子计数器统计 `2 s` 内完成的总请求数，并 `b.ReportMetric` 输出 `req/s`：

| 子基准 | req/s | errs |
| --- | --- | --- |
| `BenchmarkCompare_Burst/daghttpbase` | **~206,000** | 0 |
| `BenchmarkCompare_Burst/daghttp`     |   **~5,100** | 0 |

差距约为 **40×**。这是端到端对照里差距最大的维度，也是评估「DAG 是否值得引入」时
最直接的数字——单步同步 echo 用 DAG 等于把吞吐砍到 ~1/40。

## 5. 主要耗时来源分解（daghttp 侧）

参考 `BenchmarkCompare_HTTP` 的 249 allocs/op 与 18.9 KiB/op，daghttp 每次请求的
分配高于 base 主要来自：

| 来源 | 估计占比 | 备注 |
| --- | --- | --- |
| `EntityRef` / `EntityTypeKey` / `GraphVersion` 构造 | 中 | 每次新建 |
| `StringCodec` 编码/解码 `Any` payload | 中 | protobuf marshal/unmarshal |
| `StartInstance` + `DrainInstance` 引擎调用 | 高 | mutation、状态机步进 |
| `GetSnapshot` 读取 | 中 | 走完 DAG 后再读一次实例 |
| 内部 mutex / atomic / map 操作 | 低 | 已用 `BaseBalancer` 等共享基础设施 |

daghttpbase 的 89 allocs/op 大头是 `rpchttp.adapt` 的 body 读取 + 信封构造，业务侧只有 2 个 alloc（与 `BenchmarkBaseHandler_Direct` 对齐）。

## 6. 结论与边界

**结论：**

- 单步同步 echo 场景下，DAG 引擎带来约 **10–11× 单请求耗时** 和 **40× 端到端吞吐下降**。
- 这部分开销与 payload 大小近似无关，主要来自引擎层 `StartInstance` + `DrainInstance` + snapshot 读取。
- 若业务只是「请求 → 1–2 步确定性计算 → 返回」，应直接走 `daghttpbase` 形态的 `rpcserver.Handler`。
- DAG 的价值不在「单步快」，而在「可观测、可恢复、可异步、可补偿、可跨实例追踪」：
  - Signal / Saga / 持久化 / 多步编排 / 跨进程 trace 关联等场景依然只有 DAG 能给。
  - 需要这些能力的接入方，应接受 10–40× 量级的同步开销，换取编排与可恢复能力。

**边界与未覆盖维度：**

- 仅测了 `payload = "hello"`（5 B）与 `payload = 1 KiB`；更大 / 更小 payload 下引擎层依然是常数级别开销，结果方向不变但具体数字会变。
- 仅覆盖同步 echo。Signal / 异步 DAG / Saga 等 DAG 真正发挥的场景不在本文档范围。
- 用 `-count=2` 跑了重复，硬件为消费级笔记本；生产服务器、关闭节能、调整 GOMAXPROCS 都会改动绝对数字。
- 当前没有跨进程（127.0.0.1 → 远端 IP）基准；同机 TCP 的开销是结果的主要背景。
