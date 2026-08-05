## Why

当前同步 DAG HTTP 应用虽可通过 `App[T]` 完成类型、单元和调用适配，但应用仍须自行拼接图加载、实体 ID、HTTP 请求解码、调用错误处理和终态响应映射。`example/daghttp` 因而以大量装配代码展示一个常见接入路径，难以成为开箱即用的应用接口。

现在补齐同步 HTTP 应用边界，可让业务仅声明图、单元与协议策略，同时保持异步 Signal/Saga 等生命周期不受同步适配器约束。

## What Changes

- 在 `app` 包增加声明式同步应用装配辅助，一次完成 App 创建、单元注册和指定图加载，并保证装配失败时释放运行时。
- 在 `pkg/rpc/server/dagbridge` 增加同步 DAG HTTP 路由适配器，将请求解码、实体 ID、`App[T].Invoke` 与响应编码组合为可注册的 `rpcserver.Handler`。
- 为字符串请求体提供简洁默认适配，同时允许应用自定义请求/响应编解码、实体 ID 和终态/错误 HTTP 映射策略。
- 使用新接口精简 `example/daghttp`，保留明确的进程生命周期、业务单元、图文件和生产接入注意事项。

## Non-goals

- 不自动暴露图目录中的全部 DAG，不引入路由或图 ID 的隐式约定。
- 不将异步 `WAITING + signal`、Saga 或异构 payload 生命周期纳入同步 HTTP 适配器。
- 不内置认证、授权、限流、持久化幂等或生产可观测性方案。
- 不改变底层 `Runtime`、`dag.Engine` 和现有 `App[T].Invoke` 的调用语义。

## Capabilities

### New Capabilities

- `synchronous-dag-http-bridge`: 将同步同构 DAG 调用以可配置策略适配为统一 RPC/HTTP 路由。

### Modified Capabilities

- `dag-invocation`: 增加面向应用的声明式同步 DAG 装配能力。
- `isolated-daghttp-example`: 示例改用应用装配与同步 HTTP 路由适配接口。

## Impact

- 受影响代码：`pkg/dag/invocation/app`、`pkg/rpc/server/dagbridge`、`example/daghttp` 及其测试。
- 将新增公共 Go API；现有 API 保持兼容，不新增外部依赖。
