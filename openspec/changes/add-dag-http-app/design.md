## Context

`app.App[T]` 负责同步 DAG 的类型、单元、图和调用，`dagbridge` 负责将一次调用转换为
传输无关的 `rpcserver.Handler`，`rpcserver.Server` 负责监听和路由。当前调用方仍需要在命令
入口分别创建并关闭 App 与 Server；`example/daghttp` 中的 `newDAGHTTPServer` 没有新增行为，
而 `registerEchoRoute` 又混合了业务端点和 bridge 的注册细节。

已归档能力已经提供 `app.Assemble` 与 `dagbridge.NewHandler`/`NewStringHandler`。本变更不得重复
这些职责，也不得使 DAG 核心包引入 RPC 或 HTTP 依赖。

## Goals / Non-Goals

**Goals:**

- 定义同步 DAG 对外服务的资源所有权与生命周期边界。
- 允许一个 `DAGHTTPApp[T]` 持有已装配的 App 与任意 `rpcserver.Server`，且保持传输无关。
- 收敛 bridge handler 的“创建后立即注册”样板。
- 将示例入口缩减为进程配置、信号处理、日志和业务声明。

**Non-Goals:**

- 不重新实现 HTTP Server、Transport 或 middleware。
- 不自动根据图目录生成路由，不创建包级全局运行时。
- 不改变 `App[T]`、`Server` 或异步 DAG API 的语义。

## Decisions

### 1. 新建独立的 `httpapp` 编排包

在 `pkg/dag/invocation/httpapp` 提供 `DAGHTTPApp[T]`，内部组合 `*app.App[T]` 和
`rpcserver.Server`。该包依赖 `app` 与 `rpcserver`，但不依赖 `pkg/rpc/server/http` 或
`net/http`；名称表达“面向 HTTP 接入的应用”，实际通过 `rpcserver.Server` 保留更换传输的能力。

备选方案是在 `app.App[T]` 添加 `Run` 或 `ServeHTTP`。这会反转既有依赖方向，使 DAG 应用层感知
RPC/HTTP，且无法自然复用其他传输。

### 2. 采用已装配依赖的构造方式

`New(dagApp, server)` 仅校验非空依赖，并不创建 App 或 Server。应用可通过既有 `app.Assemble`
和 `rpchttp.NewHTTPServer` 自主选择装配与传输。构造器不接收巨型配置结构，也不猜测图、路由或
协议映射。

备选方案是单一配置构造器同时接收 codec、units、graphs、地址及路由。该方案会复制既有装配和
Server Options，且会把业务端点策略固定到框架中。

### 3. 生命周期由编排器统一回收

`Run(ctx)` 委托 `server.Start(ctx)`；`Shutdown(ctx)` 委托 Server 的优雅关闭；`Close()` 先调用
`server.Close()` 阻止新流量，再调用 `dagApp.Close()` 释放 DAG 资源。两个关闭错误使用
`errors.Join` 保留。关闭操作必须可安全重复调用，并不得因为一个资源的关闭错误跳过另一个资源。

`New` 不拥有调用方在构造前创建依赖时的失败回收；高阶构造器若在未来创建依赖，才承担该责任。

### 4. bridge 新增显式注册便利函数

`dagbridge.Register` 接收 `rpcserver.Server`、`rpcserver.Route` 和 `HandlerConfig[T]`，先复用
`NewHandler` 做全部校验与构造，再调用 `Server.Handle`。`RegisterString` 同样复用
`NewStringHandler`。它们不接收地址、不启动 Server，因而可用于任意传输、middleware 组合和
`DAGHTTPApp`。

### 5. 路由所有权仍归业务应用

`DAGHTTPApp.Handle` 仅透明委托 `server.Handle`。业务调用 `dagbridge.Register*` 或自定义
handler 注册端点；编排器不会将 `string`、图 ID 或响应状态语义固定在泛型类型中。

## Risks / Trade-offs

- [新增薄包装导致重复抽象] → 仅承载 App 与 Server 的组合生命周期，不复制其路由或执行行为。
- [名称含 HTTP 而底层可换传输] → 文档明确其是 HTTP 接入语义的应用模板，内部仍只依赖 RPC 抽象。
- [Close 的并发或重复调用不一致] → 通过互斥与一次性关闭结果保证两个下游资源最多关闭一次。
- [默认 bridge 映射被误用于生产] → 继续由调用方显式传入 `StringHandlerConfig` 覆盖映射策略。

## Migration Plan

1. 增加 `httpapp` 包和 `dagbridge.Register*`，不修改现有公开 API。
2. 迁移 `example/daghttp` 到新的编排器，保留现有 `POST /echo` 语义。
3. 运行相关包测试、示例构建和根模块测试。
4. 若需要回滚，示例可恢复到直接调用 `srv.Start` 与各自 `defer Close`；新增 API 不影响既有调用方。

## Open Questions

- 无。首版仅支持接收已装配依赖；是否添加高阶 Build/Assemble 构造器将在真实调用方出现重复模式后再决定。
