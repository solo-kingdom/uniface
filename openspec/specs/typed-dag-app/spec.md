# typed-dag-app Specification

## Purpose

提供 codec 驱动的泛型 `App[T]` 门面，用于同构同步 DAG 调用：以单一 payload 类型 `T` 注册实体、适配 compute unit，并完成请求式 Invoke。
## Requirements
### Requirement: 泛型 payload codec

`pkg/dag/invocation/app` SHALL 提供 `Codec[T]`，用于定义单一 DAG payload 类型的
`google.protobuf.Any` 边界。Codec SHALL 提供 payload type URL、输入值编码和终态 snapshot 解码
能力；`StringCodec` SHALL 实现 `Codec[string]`，并使用
`type.googleapis.com/google.protobuf.StringValue`。

#### Scenario: StringCodec 往返编解码

- **WHEN** 调用方使用 `StringCodec` 编码字符串 `"hello"`，再从携带该 payload 的 snapshot 解码
- **THEN** 解码结果 SHALL 为 `"hello"`
- **AND** 编码后的 payload type URL SHALL 为 `google.protobuf.StringValue` 的 type URL

#### Scenario: codec 报告编码错误

- **WHEN** 一个 `Codec[T]` 在编码或解码时返回 error
- **THEN** App SHALL 向调用方返回该 error
- **AND** SHALL NOT panic 或静默替换 payload

### Requirement: 泛型 DAG 应用门面

`pkg/dag/invocation/app` SHALL 提供 `App[T]`，它嵌入 `Runtime`、绑定一个由 `Codec[T]` 注册的
`EntityTypeKey`，并服务于输入、compute unit 与终态输出均为 `T` 的同步 DAG 调用。

`NewApp[T](codec Codec[T], opts ...Option) (*App[T], error)` SHALL 使用 codec 的 type URL 注册
实体类型；默认 `entityType` 为 `"app.Generic"`、`schemaVersion` 为 `"v1"`，调用方可通过
`WithEntityType` 和 `WithSchemaVersion` 覆盖。注册失败时 SHALL 关闭底层 Runtime 并返回 error。
成功创建时，App SHALL 按 `app-lifecycle-observability` 规格发布 `app.created` 生命周期事件。
App SHALL NOT 自动注册业务单元、graph 或 fixture，且 SHALL NOT 替代底层 Runtime 的异构与异步 API。

#### Scenario: 构造 string App

- **WHEN** 调用 `NewApp[string](StringCodec{})`
- **THEN** 返回的 App SHALL 注册 type URL 为 `google.protobuf.StringValue` 的实体类型
- **AND** 其 TypeKey SHALL 使用默认 entity type `"app.Generic"` 与 schema version `"v1"`

#### Scenario: 覆盖实体类型配置

- **WHEN** 调用 `NewApp[string](StringCodec{}, WithEntityType("daghttp.Generic"), WithSchemaVersion("v2"))`
- **THEN** 返回的 App SHALL 注册 entity type `"daghttp.Generic"` 与 schema version `"v2"`

#### Scenario: 创建 App 发布生命周期事件

- **WHEN** 调用方以 lifecycle hook 创建 string App
- **THEN** hook SHALL 接收包含 App 实体类型和 schema version 的 `app.created` 事件

### Requirement: 泛型单元注册与同步调用

`App[T]` SHALL 提供 `RegisterUnit(Unit[T]) error`、`RegisterUnits([]Unit[T]) error` 与
`Invoke(context.Context, graphID, entityID string, input T) (*Result[T], error)`。
`Unit[T]` SHALL 包含 `ID string` 与 `Func func(context.Context, T) (T, error)`；App SHALL 将该函数
适配为输入和输出 TypeKey 都为其绑定 TypeKey 的 `dag.ComputeUnit`。

单项注册失败时 App SHALL 在返回错误前关闭 Runtime。批量注册 SHALL 按输入顺序执行，在首个失败处
停止、关闭 Runtime，且 SHALL NOT 回滚此前成功的注册。成功注册每个单元后，App SHALL 按
`app-lifecycle-observability` 规格发布 `compute_unit.registered` 生命周期事件。Invoke SHALL 隐藏
TypeKey；`Result[T]` SHALL 暴露调用状态，并且仅在 COMPLETED 且解码成功时设置 Value。

#### Scenario: 注册并调用 string unit

- **WHEN** 在 `App[string]` 注册 echo `Unit[string]`、加载引用该 unit 的图，并调用 `Invoke(ctx, "echo", "e1", "hello")`
- **THEN** 调用方不需要提供 TypeKey
- **AND** 返回 Result 的状态 SHALL 为 COMPLETED，Value SHALL 为该 unit 的 string 输出

#### Scenario: 批量注册失败关闭 App

- **WHEN** `RegisterUnits` 中某项的 ID 重复或底层注册返回 error
- **THEN** App SHALL 停止注册后续单元并关闭 Runtime
- **AND** 此前成功注册的单元 SHALL NOT 被回滚
- **AND** 后续 Invoke SHALL 返回 "`runtime closed`" 类错误而非 panic

#### Scenario: 成功注册单元发布生命周期事件

- **WHEN** 调用方成功注册一个 string unit
- **THEN** hook SHALL 接收包含该 unit ID 的 `compute_unit.registered` 事件

