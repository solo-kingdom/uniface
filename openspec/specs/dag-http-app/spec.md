# dag-http-app Specification

## Purpose
TBD - created by archiving change add-dag-http-app. Update Purpose after archive.
## Requirements
### Requirement: 同步 DAG HTTP 应用编排门面

系统 SHALL 在 `pkg/dag/invocation/httpapp` 提供泛型 `DAGHTTPApp[T]`，组合一个非空
`*app.App[T]` 与一个非空 `rpcserver.Server`。`New[T](dagApp, server)` SHALL 在任一依赖为 nil
时返回 error，且不得启动监听、注册隐式路由、创建包级状态或关闭调用方提供的依赖。

该包 SHALL 仅依赖 `pkg/dag/invocation/app` 与 `pkg/rpc/server`，SHALL NOT 依赖
`pkg/rpc/server/http`、`net/http` 或具体 HTTP 路由库。

#### Scenario: 创建传输无关编排器

- **WHEN** 调用方将已装配的 `App[string]` 和自定义 `rpcserver.Server` 传入 `New`
- **THEN** SHALL 返回可供注册路由和运行的 `DAGHTTPApp[string]`
- **AND** 在调用 `Run` 前 Server SHALL NOT 开始监听

#### Scenario: 拒绝空依赖

- **WHEN** 调用方以 nil App 或 nil Server 调用 `New`
- **THEN** SHALL 返回 error
- **AND** SHALL NOT panic 或尝试关闭另一个依赖

### Requirement: 路由与运行生命周期委托

`DAGHTTPApp[T]` SHALL 提供 `Handle(route, handler)` 与 `Run(ctx)`；前者 SHALL 委托持有的
`rpcserver.Server.Handle`，后者 SHALL 委托 `rpcserver.Server.Start(ctx)` 并返回其结果。
`DAGHTTPApp[T]` SHALL 提供 `Shutdown(ctx)` 并委托 `rpcserver.Server.Shutdown(ctx)`。

#### Scenario: 注册并运行服务

- **WHEN** 调用方通过 `DAGHTTPApp.Handle` 注册处理器后调用 `Run(ctx)`
- **THEN** 编排器 SHALL 将相同路由和处理器交给底层 Server
- **AND** SHALL 以相同 context 调用底层 Server 的 `Start`

### Requirement: 统一资源关闭

`DAGHTTPApp[T].Close()` SHALL 先关闭持有的 `rpcserver.Server`，再关闭持有的 `app.App[T]`。
两个操作均 SHALL 尝试执行一次；任一操作失败 SHALL NOT 阻止另一个操作执行，返回值 SHALL 保留
所有关闭错误。重复调用 `Close` SHALL NOT 再次关闭任一底层资源，且 SHALL 返回首次关闭的结果。

#### Scenario: Server 关闭失败仍关闭 DAG App

- **WHEN** 底层 Server 的 `Close` 返回 error
- **THEN** `DAGHTTPApp.Close` SHALL 仍调用底层 App 的 `Close`
- **AND** 返回的 error SHALL 可识别 Server 的关闭错误

#### Scenario: 重复关闭

- **WHEN** 已成功调用一次 `DAGHTTPApp.Close`
- **THEN** 再次调用 `Close` SHALL NOT 再次调用底层 Server 或 App 的 `Close`

