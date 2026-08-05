## MODIFIED Requirements

### Requirement: 类型化请求调用辅助

系统 SHALL 为请求式 DAG 调用提供类型化 payload 辅助。`app.App[T]` SHALL 通过调用方提供的
`Codec[T]` 复用 protobuf `Any` codec 能力；底层 `Runtime` 与 `invocation.Invoker` SHALL 保持
类型无关，继续可被需要异构 payload 或复杂生命周期的调用方直接使用。

#### Scenario: codec 驱动的请求调用

- **WHEN** 调用方使用 `App[T]` 传入 graph ID、entity ID 与 `T` payload 发起请求式调用
- **THEN** 系统 SHALL 通过绑定的 Codec 将输入编码为 payload 并调用底层 Invoker
- **AND** 当实例排空至 `COMPLETED` 且终态 snapshot 可解码时返回 `T` 值

#### Scenario: 失败终态保留结果

- **WHEN** DAG 排空至 `FAILED`、`COMPENSATED` 或 `CANCELLED`
- **THEN** 类型化调用 SHALL 返回包含实例状态与可读取 snapshot 的结果信息
- **AND** 不得把失败终态伪装成 `COMPLETED`

#### Scenario: WAITING 状态不被隐藏

- **WHEN** DAG 排空后进入 `WAITING`
- **THEN** 类型化调用 SHALL 向调用方暴露 `WAITING` 状态
- **AND** 不得继续同步等待外部 signal

### Requirement: 简化注册与图加载辅助

系统 SHALL 提供上层注册与图加载辅助，降低请求式调用场景中注册实体类型、Go ComputeUnit、
ComputeUnitDef 与 graph 文件的样板代码。`App[T]` SHALL 使用绑定 Codec 的 type URL 注册实体类型，
并将 `T → T` 函数适配为 compute unit；公共 Loader 的“只解析文档、不绑定文件定位”契约 SHALL
保持不变。

#### Scenario: 注册 codec 实体类型

- **WHEN** 调用方使用 `NewApp[T]` 提供 Codec、entity type 与 schema version
- **THEN** 系统 SHALL 注册对应 `EntityTypeRegistration`
- **AND** payload type URL SHALL 来自该 Codec

#### Scenario: 注册函数式 compute unit

- **WHEN** 调用方在 `App[T]` 注册一个以 `T` 为输入并产出 `T` 的函数式 compute unit
- **THEN** 系统 SHALL 注册匹配的 `ComputeUnitDef`
- **AND** 系统 SHALL 将该函数适配为 `dag.ComputeUnit` 实现

#### Scenario: 按文件加载图

- **WHEN** 调用方通过轻量封装加载 YAML 或 JSON graph 文件
- **THEN** 系统使用公共 Loader 解析文档
- **AND** 校验并注册返回的 `GraphSpec` 与内联 `ComputeUnitDef`

#### Scenario: 按 graph ID 从目录加载图

- **WHEN** 调用方配置 graph 目录并按 graph ID 加载图
- **THEN** 系统按上层约定定位图文件并完成加载注册
- **AND** 公共 Loader 包本身 SHALL NOT 新增固定目录或文件名约定

## REMOVED Requirements

### Requirement: StringApp 类型化运行时门面

**Reason**: 该门面将通用 App 装配模式固定为 string payload，已由 codec 驱动的 `App[T]` 替换。

**Migration**: 使用 `NewApp[string](StringCodec{}, opts...)` 创建应用，将 `StringUnit` 改为
`Unit[string]`，并将 `InvokeString` 改为 `Invoke`；不再使用 `Runtime.RegisterString*`、
`Runtime.InvokeString`、`StringCall` 或 `StringCallResult`。
