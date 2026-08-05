# synchronous-dag-http-bridge Specification

## Purpose
TBD - created by archiving change add-dag-http-application-adapter. Update Purpose after archive.
## Requirements
### Requirement: 可配置的同步 DAG RPC handler

`pkg/rpc/server/dagbridge` SHALL 提供由 `*app.App[T]`、固定 graph ID 与调用方策略构造的泛型 `rpcserver.Handler`。该 handler SHALL 对每个请求依次解码输入、生成非空 entity ID、调用 `App[T].Invoke`，并以调用方提供的终态映射或错误映射产生 `rpcserver.Response`。

构造 API SHALL 不自行注册路由、不持有包级可变状态，也不得绕过 `App[T].Invoke` 调用底层 Engine。

#### Scenario: 已解码请求同步完成

- **WHEN** handler 成功解码请求、生成 entity ID，且 Invoke 返回 `COMPLETED` 的 `Result[T]`
- **THEN** handler SHALL 将该 Result 传给调用方的终态映射策略
- **AND** SHALL 返回该策略产生的 `rpcserver.Response`

#### Scenario: 请求解码或调用失败

- **WHEN** 请求解码、entity ID 生成或 Invoke 返回 error
- **THEN** handler SHALL 将该 error 传给调用方的错误映射策略
- **AND** SHALL NOT 返回未经映射的内部错误详情

### Requirement: string 请求体便利 handler

`pkg/rpc/server/dagbridge` SHALL 为 `App[string]` 提供便利 handler，默认将 `rpcserver.Request.Body` 作为 string 输入，并在 `COMPLETED` 时以终态 string 值作为 HTTP 200 响应体。便利 handler SHALL 接受调用方提供的 `EntityIDGen` 或等价的请求级 ID 策略，且 SHALL 支持覆盖默认终态和错误映射。

除 `COMPLETED` 外的终态和调用错误，默认响应 SHALL 为 HTTP 500 且不得包含 DAG payload 或底层 error 文本。

#### Scenario: string body 经 echo 图返回完成态值

- **WHEN** POST handler 接收 body `"hello"`，并调用 echo 图得到 `COMPLETED` 和值 `"echo:hello, hello"`
- **THEN** handler SHALL 返回 HTTP 200
- **AND** 响应体 SHALL 为 `"echo:hello, hello"`

#### Scenario: 默认失败响应不泄露内部信息

- **WHEN** string handler 的 Invoke 返回 error 或结果不是 `COMPLETED`
- **THEN** handler SHALL 返回 HTTP 500
- **AND** 响应体 SHALL NOT 包含输入 payload、终态 payload 或底层 error 文本

### Requirement: 同步适配边界

同步 DAG HTTP handler SHALL 仅服务于一次 `App[T].Invoke` 可完成的请求式调用。它 SHALL NOT 自动等待 `WAITING` 的外部 signal、注册 signal 路由，或将 `WAITING` 映射为成功响应。

#### Scenario: 图进入 WAITING

- **WHEN** Invoke 返回状态为 `WAITING` 的结果
- **THEN** handler SHALL 使用终态映射策略或 string 便利 handler 的默认失败响应
- **AND** SHALL NOT 继续等待或调用底层 Engine 推进实例

