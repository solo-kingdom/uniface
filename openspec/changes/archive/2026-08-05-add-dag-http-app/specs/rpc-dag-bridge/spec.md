## ADDED Requirements

### Requirement: 同步 DAG handler 的显式路由注册

`dagbridge` SHALL 提供将已配置同步 DAG handler 注册至传输无关 `rpcserver.Server` 的便利 API。
泛型注册函数 SHALL 接收 `rpcserver.Server`、`rpcserver.Route` 与 `HandlerConfig[T]`，复用
`NewHandler` 的校验和构造语义后调用 `Server.Handle`。string 便利注册函数 SHALL 复用
`NewStringHandler` 并接收其对应配置。

注册便利 API SHALL NOT 创建或启动 Server，不得依赖 `pkg/rpc/server/http` 或 `net/http`，也不得
绕过 `NewHandler`/`NewStringHandler` 的错误处理。

#### Scenario: 注册泛型同步 DAG 路由

- **WHEN** 调用方传入有效的 Server、Route 和 `HandlerConfig[string]`
- **THEN** bridge SHALL 向该 Server 注册一个由配置构造的 handler
- **AND** 后续请求 SHALL 遵循 `NewHandler` 的解码、实体 ID、调用及响应映射语义

#### Scenario: handler 配置无效时不注册路由

- **WHEN** 调用方传入缺少 Decode、EntityID、MapResult 或 MapError 的 `HandlerConfig`
- **THEN** 注册函数 SHALL 返回与 `NewHandler` 一致的 error
- **AND** SHALL NOT 调用 Server 的 `Handle`
