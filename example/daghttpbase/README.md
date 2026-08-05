# DAGHTTPBase 示例

`daghttpbase` 是 `example/daghttp` 的「非 DAG 对照版」。它在不引入任何 DAG / Engine /
LineStore / Codec / Graph 抽象的前提下，复刻 `POST /echo` 端点：把请求 body 当成
`string` 输入，输出 `echo:hello, <body>`，与 daghttp 在同一 fixture 上行为完全一致。

两个示例共享：

- 同一份传输（`pkg/rpc/server/http` 提供的标准库 HTTP transport）
- 同一份服务抽象（`rpcserver.Server`）
- 同一份路由形状（`POST /echo`）
- 同一份日志包装（`pkg/ulog`）

唯一差异：daghttpbase 把 hello→echo 这条流水线折叠成一次普通函数调用，不启动
DAG 引擎、不构造 `EntityRef`、不调用 `StartInstance`/`DrainInstance`、不读 snapshot。

## 运行

从仓库根目录执行：

```bash
go build ./example/daghttpbase
go test ./example/daghttpbase
go run ./example/daghttpbase
```

默认监听 `:8088`，可通过 `-addr` 覆盖：

```bash
go run ./example/daghttpbase -addr :18088
```

服务启动后验证：

```bash
curl -i -X POST http://localhost:8088/echo -d 'hello'
# HTTP/1.1 200 OK
#
# echo:hello, hello
```

## 与 daghttp 的对照

| 维度 | daghttp | daghttpbase |
| --- | --- | --- |
| 入口 | `app.App[string]` + `dagbridge.RegisterString` | 普通 `rpcserver.Handler` |
| 业务计算 | DAG 图（`hello` → `echo`） | 函数直接拼接 |
| 引擎开销 | `StartInstance` + `DrainInstance` + snapshot 读取 | 无 |
| Payload 编码 | `StringCodec` + protobuf `Any` | `string(req.Body)` |
| 实体 ID | `EntityIDGen` 每次生成 | 不需要 |

`go test ./example/daghttpbase` 中包含 `TestExampleDoesNotDependOnDAG`，会用
正则禁止示例源码里出现 `pkg/dag`、`api/dag`、`EntityRef`、`StartInstance` 等
DAG 概念字符串——保证仓库里的对照版不会随 DAG 改动而漂移。

## 基准对照

仓库内已包含 `bench_test.go`，把两个端点放在同一进程里跑：

```bash
go test -bench=BenchmarkCompare -benchtime=1s -run=^$ ./example/daghttpbase
```

子基准覆盖：

- `BenchmarkCompare_HTTP`：单 goroutine 顺序请求
- `BenchmarkCompare_Parallel`：并发请求（`RunParallel`，默认 `GOMAXPROCS` goroutines）
- `BenchmarkCompare_LargeBody`：1 KiB body
- `BenchmarkCompare_Burst`：固定时长（2s）64 路并发吞吐（req/s）
- `BenchmarkBaseHandler_Direct`：不走 HTTP，仅调用 handler 自身（纯业务基线）

详细数字与分析见 `docs/benchmarks/daghttp-vs-daghttpbase.md`。若环境里没有
`example/daghttp/fixtures/graphs/`，DAG 子基准会自动 `Skip`，daghttpbase 自身
仍可跑。

## 接入方需要关注

本示例同样不是生产模板，仅承担「无 DAG 对照」职责。接入方需要自行决定：

- 是否真的需要 DAG 的编排能力——若只需 1–2 步流水线，daghttpbase 形态更快、
  资源占用更少；多步、Signal、补偿、跨实例追踪场景仍应使用 daghttp。
- DAG 引擎的代价会随实体数量、并发和图规模线性增长，对照 `docs/benchmarks/`
  的数字判断是否值得。
- 不要把对照结果外推到不同 workload：daghttp 的优势在「持久化/异步/Signal」，
  而非单次同步 echo。

## 微基准与 profile

`bench_micro_test.go` 把 DAG 路径拆成业务阶段微基准（不打 HTTP），便于定位瓶颈：

- `BenchmarkMicro_AppInvoke`：纯 `App.Invoke` 一次同步 echo 的 DAG 引擎成本
- `BenchmarkMicro_EntityIDGen`：`EntityIDGen.Next()` 单次开销
- `BenchmarkMicro_StringCodecEncode`：`StringCodec` protobuf marshal 开销
- `BenchmarkMicro_BurstUnderManyInstances`：64 路并发 200ms 窗口，演示 DAG 引擎在
  store 中残留多个实例时的退化

```bash
go test -bench=BenchmarkMicro_ -benchtime=1s -run=^$ ./example/daghttpbase
```

完整 profile 分析（含 `pprof` 解读、CPU / 内存热点、瓶颈根因、优化方向与伪代码）
见 `docs/benchmarks/daghttp-profile-analysis.md`。一句话结论：DAG 引擎在同步 echo
这种只关心一个 ref 的场景下，每次 `DrainInstance` 都要扫描全表（`ListRunnableInstances`
+ `ListWaitingTimeouts`），合计约占 ~32% CPU，是 10–40× 差距的根因。
