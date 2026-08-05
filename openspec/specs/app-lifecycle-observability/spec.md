# app-lifecycle-observability Specification

## Purpose
TBD - created by archiving change add-app-lifecycle-debug-logging. Update Purpose after archive.
## Requirements
### Requirement: 可选生命周期事件观察

`pkg/dag/invocation/app` SHALL 提供 `LifecycleEvent` 与 `LifecycleHook`，并通过
`WithLifecycleHook` 允许调用方为一个 App Runtime 配置生命周期观察器。`LifecycleEvent` SHALL
携带事件名称，以及适用时的实体类型、schema 版本、单元 ID、图 ID 和图文件路径。

未配置任何 lifecycle hook 时，App SHALL NOT 向标准输出、标准错误或全局 logger 写入生命周期信息。
多个 hook 配置时，App SHALL 按它们作为 Option 被提供的顺序调用。

#### Scenario: 默认 App 保持静默

- **WHEN** 调用方创建、装配并使用未配置 lifecycle hook 或调试 logger 的 App
- **THEN** App SHALL NOT 自行产生日志输出

#### Scenario: 多个 hook 按配置顺序接收事件

- **WHEN** 调用方依次配置两个 lifecycle hook 并成功创建 App
- **THEN** 两个 hook SHALL 各接收一次 `app.created` 事件
- **AND** 第一个 hook SHALL 先于第二个 hook 被调用

### Requirement: 成功状态变更的生命周期事件

App SHALL 仅在相应状态变更成功后发布生命周期事件。成功创建并注册实体类型后，App SHALL 发布
`app.created`；成功注册 compute unit 后，App SHALL 发布 `compute_unit.registered`；成功注册图与其
内联 compute unit 定义并记录来源路径后，App SHALL 发布 `graph.loaded`。

`app.created` 事件 SHALL 包含 App 的实体类型和 schema 版本；`compute_unit.registered` SHALL
包含已注册单元 ID；`graph.loaded` SHALL 包含已注册图 ID 与实际加载文件路径。

#### Scenario: Assemble 发布完整成功事件序列

- **WHEN** 调用方使用一个 unit 和一个图成功调用 `Assemble`
- **THEN** hook SHALL 依次接收 `app.created`、`compute_unit.registered` 与 `graph.loaded` 事件
- **AND** 每个事件 SHALL 包含其要求的标识字段

#### Scenario: 注册失败不发布成功事件

- **WHEN** compute unit 注册失败
- **THEN** App SHALL NOT 为该 unit 发布 `compute_unit.registered` 事件

#### Scenario: 观察器 panic 不影响装配

- **WHEN** 一个 lifecycle hook 在接收成功事件时 panic
- **THEN** App SHALL 恢复该 panic 并继续其既有的成功控制流
- **AND** 已成功完成的装配状态 SHALL 保持可用

### Requirement: 标准库调试日志适配

`pkg/dag/invocation/app` SHALL 提供 `WithDebugLogger(*log.Logger)`，以将生命周期事件输出到调用方
提供的标准库 logger。该选项 SHALL NOT 使用包级或全局 logger。

调试日志 SHALL 使用中文事件文本：`app.created` 输出“事件=App已创建”及实体类型、schema 版本；
`compute_unit.registered` 输出“事件=Compute单元已注册”及单元 ID；`graph.loaded` 输出
“事件=DAG图已加载”及图 ID、图文件路径。

#### Scenario: 调试 logger 输出 App 装配日志

- **WHEN** 调用方配置 `WithDebugLogger(logger)` 并成功装配包含一个 unit 和一个图的 App
- **THEN** logger SHALL 收到 App 创建、compute 单元注册和 DAG 图加载各一条中文日志

