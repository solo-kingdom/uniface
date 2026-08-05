## Why

同步 DAG 应用虽已有 `App[T]`、装配器与 `dagbridge`，但调用方仍需分别持有 DAG 运行时和
`rpcserver.Server`，自行协调路由注册、启动及关闭顺序。缺少一个明确的应用服务边界，导致示例
入口承担资源编排职责，也容易让接入方错误地重复包装为通用 HTTP Server。

## What Changes

- 新增 `DAGHTTPApp[T]`，组合一个已装配的 `app.App[T]` 与传输无关的 `rpcserver.Server`。
- 提供路由委托、阻塞运行、优雅停止和统一关闭能力，并明确底层资源的所有权与关闭顺序。
- 扩展 `dagbridge` 的路由注册便利 API，使其将既有 handler 配置直接注册到任意
  `rpcserver.Server`，不依赖具体 HTTP 传输。
- 将 `example/daghttp` 迁移为使用 `DAGHTTPApp` 作为服务编排边界；进程参数、信号和日志仍由
  命令入口负责。

## Non-goals

- 不新增或替代 `pkg/rpc/server/http` 的 HTTP 监听、路由分派与优雅关闭实现。
- 不让 `app.App[T]` 依赖 RPC、HTTP 或 `net/http`。
- 不为异步 Signal/Saga、异构 payload 或持久化运行时设计服务封装。
- 不规定认证、鉴权、限流、幂等、监控或业务错误码策略。

## Capabilities

### New Capabilities

- `dag-http-app`: 为同步 DAG 提供组合运行时、RPC Server 与服务生命周期的应用编排门面。

### Modified Capabilities

- `rpc-dag-bridge`: 增加将已配置的同步 DAG handler 注册到传输无关 RPC Server 的便利能力。
- `isolated-daghttp-example`: 示例使用公共 DAG HTTP 应用编排门面启动并关闭服务。

## Impact

- 新增 `pkg/dag/invocation/httpapp`（导出类型命名以实现阶段最终确定）及其测试。
- 受影响代码为 `pkg/rpc/server/dagbridge`、`example/daghttp` 及对应测试。
- 新增公共 Go API，不引入外部依赖，也不改变既有 `app.App`、`rpcserver.Server` 和 HTTP 传输 API。
