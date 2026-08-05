## Context

`App[T]` 已经封装实体类型注册、`T → T` compute unit 适配和同步 `Invoke`，但一个同步 HTTP 应用仍须在每个入口重复装配 App、注册单元、加载图，并手写“请求 → entity ID → Invoke → HTTP 响应”的固定链路。`example/daghttp` 仅有两个业务 unit，仍需要大量胶水代码。

`dagsignal` 使用底层 Engine 实现 `WAITING + signal` 异步协议，证明同步 HTTP 调用不能成为所有 DAG 生命周期的统一入口。根模块也保持零外部依赖，且 `pkg/rpc/server/dagbridge` 已是从 DAG 结果到统一 RPC 响应的依赖方向。

## Goals / Non-Goals

**Goals:**

- 为同构、同步、一次排空的 DAG 提供可声明装配方式。
- 将同步 DAG 的 HTTP 路由重复代码收敛到 `dagbridge`，而不耦合 `app` 与 RPC。
- 提供 string body 的最短接入路径，同时使协议、ID 和错误语义可由业务替换。
- 保持现有 `App[T]`、`Runtime` 和底层 Engine API 的兼容性。

**Non-Goals:**

- 不为异步 signal、Saga 或异构 payload 设计 HTTP 路由器。
- 不让框架猜测业务图、路由、认证、幂等键或业务错误码。
- 不将业务 payload 或内部错误详情作为默认外部响应策略。

## Decisions

### 1. 在 `app` 增加显式的应用装配器

新增泛型装配配置和构造入口（具体导出名称在实现时以现有命名风格确定），接收 codec、Runtime/App 选项、`[]Unit[T]` 及待加载的 graph ID。构造器按“创建 App → 注册单元 → 加载图”的顺序执行，任一步失败都关闭 App 并返回带上下文的错误。

这把资源所有权和启动期校验集中在 DAG 应用层；调用方仍显式拥有图目录、单元和要加载的图，不产生隐式扫描或业务全局状态。

备选方案：只为 `NewApp[string]` 增加简写构造器。该方案不能解决 unit/graph 装配样板，也将便利性限制为 string。

### 2. 将同步 HTTP 适配器放在 `pkg/rpc/server/dagbridge`

新增泛型 handler 构造器，持有 `*app.App[T]` 与固定 graph ID，并通过注入的函数完成：

- `rpcserver.Request → T` 请求解码；
- `rpcserver.Request → entity ID` 生成；
- `Result[T] → *rpcserver.Response` 终态映射；
- `error → *rpcserver.Response` 调用或解码错误映射。

构造器返回标准 `rpcserver.Handler`，由应用决定何时、在哪条 `Route` 上调用 `Server.Handle`。为 `string` 提供使用 request body 与 UTF-8 response body 的便利构造器；默认 entity ID 使用调用方提供的 `EntityIDGen`，避免包级计数器。

备选方案：在 `App[T]` 上提供 `HandleHTTP`。这会让 DAG 应用包依赖 RPC 层，破坏现有依赖方向。另一方案是让 bridge 自动注册整台 Server；这会隐藏路由与中间件组合，也无法适应不同应用协议。

### 3. 默认便利路径保持保守，策略必须可替换

string 便利 handler 仅将完成态映射为成功响应；应用须可替换终态和 error 映射，以决定客户端错误、业务失败、是否暴露错误详情和响应头。现有 `ResponseForTerminalResult` 作为兼容的低层纯函数保留，不再是新适配器唯一的响应策略。

备选方案：统一把所有非完成态映射为 500 并输出终态值。该做法不满足生产协议和信息泄露边界，且无法表达异步状态。

### 4. 示例保留应用层责任

`example/daghttp` 继续保留 `main` 的监听、取消、日志、业务 unit 与图 fixture；仅将 DAG 装配和 `/echo` 的固定同步调用链替换为新公共 API。示例不将生产横切能力包装进框架。

## Risks / Trade-offs

- [泛型 handler 配置过多导致便利性未改善] → 提供 string 专用便捷入口，并用示例验证业务调用端显著缩短。
- [默认 HTTP 错误语义被误用于生产] → 文档明确默认策略仅供演示，且映射函数可替换。
- [装配器与已有 `NewApp` 语义分叉] → 装配器只组合现有公开操作，不改变其注册、加载和关闭契约。
- [同步适配器被误用于 WAITING 图] → 文档和测试明确其仅适用于 `Invoke` 的同步终态协议；异步应用继续使用 Engine API。

## Migration Plan

1. 先新增装配器与 bridge handler，保留全部既有 API。
2. 以 `example/daghttp` 迁移验证新的公共接入路径及错误处理边界。
3. 运行根模块测试与示例构建测试；若出现问题，示例可回退到现有显式组合代码，新增 API 不影响既有调用方。

## Open Questions

- string 便利 handler 的默认非完成态响应是否沿用现有 500 行为，还是要求调用方显式提供终态映射；实现前应以“最小演示便利性”与“安全默认值”取舍为准。
