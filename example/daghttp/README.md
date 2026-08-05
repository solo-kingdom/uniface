# DAG HTTP 示例

本目录是同步 DAG HTTP 编排的最小可运行样板：`POST /echo` 创建独立 DAG 实例，经
`daghttp.hello → daghttp.echo` 图排空到终态，并返回终态 payload。

示例直接使用 `app.Assemble`、`app.StringCodec`、`pkg/rpc/server/http` 与
`dagbridge.NewStringHandler` 公共 API；不依赖 `lab/` 子模块，也不与其他 `example/` 共享
业务代码、fixture、配置或运行时状态。

## 运行

从仓库根目录执行：

```bash
go build ./example/daghttp
go test ./example/daghttp
go run ./example/daghttp
```

默认监听 `:8086`，并从 `example/daghttp/fixtures/graphs` 加载 echo 图。可通过参数覆盖：

```bash
go run ./example/daghttp -addr :18086 -graph-dir /path/to/graphs
```

服务启动后验证：

```bash
curl -i -X POST http://localhost:8086/echo -d 'hello'
# HTTP/1.1 200 OK
#
# echo:hello, hello
```

## 运行日志

日志输出到标准错误，使用 `事件` 字段标识生命周期和请求阶段。每个 `/echo` 请求都会生成唯一的
`实体ID`；用它可以串联 `HTTP请求开始`、`DAG调用完成` 或 `DAG调用失败` 日志。为避免把业务数据
写入日志，日志只记录请求和响应的字节数，不记录请求 payload 或成功响应内容。

启动时会记录图目录、图 ID、已注册的 compute unit 和路由。

## 接入方需要关注

这是公共 API 的最小组合示例，不是生产 HTTP 服务模板。接入到业务服务时，至少应补齐：

- **同步边界与失败语义**：`NewStringHandler` 仅适合一次 `Invoke` 即可返回的同步图；它不会等待
  `WAITING` 状态的外部 signal。默认将调用错误和所有非 `COMPLETED` 终态映射为不含内部详情的 HTTP
  500。接入方可通过 `StringHandlerConfig.MapResult` 与 `MapError` 依业务协议细分可重试错误、客户端错误
  和业务失败。
- **关联与幂等**：示例为每次 HTTP 请求新建实体 ID，适合演示但不保证客户端重试的幂等性。若业务需要
  重试、查询或跨服务追踪，应使用业务请求 ID/trace ID 作为关联键，并设计持久化与幂等策略。
- **输入与安全**：请求体会原样作为 string payload 传入 DAG；示例没有认证、授权、内容校验、请求体大小
  限制或限流。暴露到公网前必须由接入方实现这些控制。
- **超时与容量**：默认 HTTP transport 的读超时为 0，且示例没有单独的 DAG 执行超时。接入方应按服务
  SLO 配置读取和执行超时，并评估并发、取消和背压策略。
- **可观测性**：将标准错误日志接入日志平台，并基于 `实体ID`、终态、HTTP 状态和耗时建立告警/指标；
  生产环境通常还需要结构化日志、分布式追踪和指标采集。
