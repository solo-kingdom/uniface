## Why

现有 `lab/app/daghttp` 虽演示了 DAG HTTP 编排，但它属于独立 Lab 子模块，并复用 Lab 配置、状态记录和应用层装配。项目需要一个可直接复制参考的 `example/{功能}` 样板间，使使用者能看到功能如何完整依赖公共底层能力，而不被 Lab 验证台的封装边界干扰。

## What Changes

- 新增 `example/daghttp`，将 `lab/app/daghttp` 的同步 DAG HTTP echo 场景迁移为 DAG 功能样板间。
- 样板间直接装配并调用公共 `pkg/dag`、`pkg/dag/invocation/app`、`pkg/rpc/server`、`pkg/rpc/server/http` 与 `pkg/rpc/server/dagbridge` 能力，不新增面向示例的运行时封装。
- 将可运行命令、DAG 图 fixture、业务 compute unit、HTTP 路由和示例说明收拢到 `example/daghttp`，使该目录可独立构建、测试和运行。
- 移除已迁移的 Lab DAG HTTP 应用及其 Lab 接入，避免一个场景维护两份实现。

## Capabilities

### New Capabilities

- `isolated-daghttp-example`: 提供彼此隔离、直接依赖公共 DAG 与 RPC 底层能力的 DAG HTTP 功能样板间。

### Modified Capabilities

- `uniface-lab`: 移除 DAG HTTP 样例作为 Lab 验证域的要求。

## Impact

- 新增根模块下的 `example/daghttp` 源码、fixture、测试与使用说明。
- 删除或调整 `lab/app/daghttp`、`lab/cmd/lab-dag-http`、Lab Makefile、compose 与 README 中的 DAG HTTP 接入。
- 不改变公共 `pkg/dag`、`pkg/rpc/server` 或 `pkg/rpc/server/dagbridge` 的 API 与既有行为。

## Non-goals

- 本次不迁移其他 Lab 域或创建通用示例框架。
- 不为多个示例引入共享运行时、共享配置或共享业务辅助包。
- 不新增持久化 DAG store、异步 signal 编排或新的 HTTP 路由协议。
