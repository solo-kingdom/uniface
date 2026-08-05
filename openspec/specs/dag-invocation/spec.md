# dag-invocation Specification

## Purpose
TBD - created by archiving change refine-dag-abstraction-layers. Update Purpose after archive.
## Requirements
### Requirement: 请求式 DAG Invoker

系统 SHALL 提供可复用的 DAG Invoker 抽象，用于对单个实例执行 `StartInstance`、`DrainInstance` 与终态 snapshot 读取。Invoker SHALL 组合现有 `dag.Engine` 与 `dag.LineStore`，不得改变 `Engine` 的既有生命周期接口语义（含作用域 Drain、Forget 保留规则与 journal 开关语义）。

同步请求式调用的默认 Options SHALL：

- 关闭全量 journal（调用方可以显式开启）；
- 在成功读取终态 snapshot 之后，对已达终态（`COMPLETED` / `FAILED` / `COMPENSATED` / `CANCELLED`）的根实例执行 Forget（或等价回收），以保持长跑内存稳态。

当 `DrainInstance` 因 `WAITING` 提前返回时，Invoker SHALL NOT 对该实例执行 Forget。Forget 失败不应掩盖已成功返回的 `InvokeResult`（实现可将 Forget 错误记入日志或次要错误通道，但 MUST 仍返回已得到的实例与 snapshot）。

#### Scenario: 成功调用并返回终态结果

- **WHEN** 调用方传入有效 `EntityRef`、`EntityTypeKey`、初始 payload 与 `GraphVersion`
- **AND** 目标图可在 `DrainInstance` 中排空至 `COMPLETED`
- **THEN** Invoker 返回包含 `EntityInstance` 与终态 `EntitySnapshot` 的结果
- **AND** 返回实例状态为 `COMPLETED`

#### Scenario: 成功终态后默认 Forget

- **WHEN** 同步 `Invoke` 排空至 `COMPLETED` 并返回结果
- **AND** 调用方未显式关闭 ForgetOnTerminal
- **THEN** 随后对该 `EntityRef` 的 `GetInstance` 返回实例不存在
- **AND** 返回给调用方的 `InvokeResult` 仍包含完整终态 Instance 与 Snapshot 拷贝

#### Scenario: 失败终态作为结果返回

- **WHEN** 目标图排空至 `FAILED`、`COMPENSATED` 或 `CANCELLED`
- **THEN** Invoker 返回当前 `EntityInstance` 与可读取到的 `EntitySnapshot`
- **AND** error 为 nil，终态到业务错误或协议错误的映射由调用方决定

#### Scenario: WAITING 实例提前返回

- **WHEN** 目标实例在排空过程中进入 `WAITING`
- **THEN** Invoker 返回状态为 `WAITING` 的 `EntityInstance`
- **AND** 不继续空转调度该实例
- **AND** 该实例记录仍保留在 store 中，可供后续 `DeliverSignal` / `DrainInstance` 使用

#### Scenario: Drain 错误透传

- **WHEN** `DrainInstance` 因上下文取消、hop 上限耗尽或底层存储错误返回 error
- **THEN** Invoker SHALL 透传该 error
- **AND** 在可读取当前实例或 snapshot 时返回部分结果
- **AND** SHALL NOT 因错误路径而对非终态实例执行 Forget

#### Scenario: 显式保留终态实例

- **WHEN** 调用方关闭 ForgetOnTerminal（或等价 Option）
- **AND** `Invoke` 成功排空至 `COMPLETED`
- **THEN** 随后 `GetInstance` 仍能查到该终态实例

### Requirement: 标准内存 Runtime 装配

系统 SHALL 提供标准内存 Runtime 装配辅助，用于创建并持有 `memory.Registry`、`memory.LineStore`、`memory.Engine` 与 Invoker。装配辅助 SHALL 支持注册实体类型、图、计算单元定义、Go 计算单元实现、补偿器与 `HttpClientResolver`。

#### Scenario: 构造可运行内存 Runtime

- **WHEN** 调用方通过装配辅助注册实体类型、计算单元定义、计算单元实现与图
- **THEN** 返回的 Runtime 能够启动并排空匹配图实例
- **AND** 调用方无需直接创建 `memory.Registry`、`memory.LineStore` 与 `memory.Engine`

#### Scenario: 不内置 lab 语义

- **WHEN** 调用方创建标准内存 Runtime 且未注册任何实体类型或计算单元
- **THEN** Runtime SHALL NOT 自动注册 `lab.Generic`、`lab.echo`、`lab.hello` 或任何 lab fixture

#### Scenario: 注入 HttpClientResolver

- **WHEN** 调用方在构造 Runtime 时注入 `dag.HttpClientResolver`
- **THEN** Runtime 内部 Engine SHALL 将 resolver 传递给 Registry
- **AND** 声明式 HttpUnit 在执行时可使用该 resolver 解析服务实例

### Requirement: Payload Codec 辅助

系统 SHALL 提供 payload codec 辅助，用于在 protobuf message 与 `anypb.Any`/`EntitySnapshot.Payload` 之间转换。Codec SHALL 作为 Invoker 外围辅助存在，Invoker 核心 API SHALL 仍支持直接传入和返回 `*anypb.Any`。

#### Scenario: protobuf message 编码为 Any

- **WHEN** 调用方传入有效 protobuf message
- **THEN** Codec 返回包含对应 type URL 与序列化字节的 `anypb.Any`

#### Scenario: snapshot payload 解码为目标 message

- **WHEN** 调用方传入包含 payload 的 `EntitySnapshot` 与目标 protobuf message
- **THEN** Codec SHALL 将 snapshot payload 解码到目标 message

#### Scenario: payload 缺失返回错误

- **WHEN** 调用方尝试解码 nil snapshot 或 nil payload
- **THEN** Codec SHALL 返回 error，而不是 panic

### Requirement: 声明式 Graph Loader

系统 SHALL 提供声明式 Graph Loader，将外部 YAML 或 JSON 文档解析为 `GraphSpec` 与可选内联 `ComputeUnitDef`。Loader SHALL 覆盖已有 DAG proto 能表达的图结构，不引入新的业务语义。

#### Scenario: 加载 compute 到 terminal 图

- **WHEN** 文档声明 graph id、version、entry、compute 节点、terminal 节点与 transition
- **THEN** Loader 返回等价的 `GraphSpec`
- **AND** 返回的 `GraphSpec` 可通过 `graph.ValidateGraphSpec`

#### Scenario: 加载内联 HttpUnit 定义

- **WHEN** compute 节点声明内联 `unit.http` 配置
- **THEN** Loader 返回对应 `ComputeUnitDef`
- **AND** 该定义的 `implementation` 为 HttpUnit 配置

#### Scenario: 不绑定 fixture 文件定位

- **WHEN** 调用方希望按 graph id 从目录加载文件
- **THEN** 公共 Loader SHALL NOT 强制约定 fixture 目录或文件名
- **AND** 文件定位由调用方或上层应用负责

### Requirement: 请求式 DAG 应用封装

系统 SHALL 在现有 Invoker、标准内存 Runtime、Loader 与 Codec 之上提供轻量应用封装，用于常见“输入 payload、执行 graph、返回终态结果”的请求式 DAG 调用场景。该封装 SHALL 组合现有底层组件，不得替换或改变 `dag.Engine`、`invocation.Invoker`、`invocation/memory.Runtime` 的既有语义。

#### Scenario: 构造独立请求式 Runtime

- **WHEN** 调用方创建轻量应用封装实例
- **THEN** 系统创建或持有一个独立的 DAG Runtime、Invoker 与注册上下文
- **AND** 不使用包级全局 Runtime 或全局注册表

#### Scenario: 底层 Invoker 仍可直接使用

- **WHEN** 调用方继续直接使用 `invocation.Invoker.Invoke`
- **THEN** 既有 `InvokeRequest`、`InvokeResult`、终态返回和错误透传语义保持不变

#### Scenario: 不内置业务语义

- **WHEN** 调用方创建轻量应用封装但未显式注册实体类型、计算单元或图
- **THEN** 系统 SHALL NOT 自动注册 `lab.Generic`、`lab.hello`、`lab.echo`、固定 graph ID 或固定 fixture 路径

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

### Requirement: 实体 ID 生成器

`pkg/dag/invocation/app` SHALL 提供 `EntityIDGen` 类型 —— 线程安全的 entity ID 序列生成器。

`Runtime.NewEntityIDGen(prefix string) *EntityIDGen` SHALL 返回以 `prefix` 为命名前缀的生成器；`prefix` 为空时使用默认值 `"dag"`。`EntityIDGen.Next() string` SHALL 返回 `<prefix>-<n>` 格式字符串，其中 `n` 为从 1 开始的全局单调递增计数器（基于 `sync/atomic.Uint64`）。

`EntityIDGen` SHALL 保证：
- 同一实例上多次并发 `Next()` 调用返回的 ID 唯一
- 多次调用返回的 ID 序列号严格单调递增
- 调用方不持有 `EntityIDGen` 的情况下，调用 `Runtime.NewEntityIDGen` 多次 SHALL 返回相互独立的生成器（不共享计数器）

#### Scenario: 计数器单调递增

- **WHEN** 创建 `gen := rt.NewEntityIDGen("http")` 并串行调用 `gen.Next()` 三次
- **THEN** 三次返回依次为 `"http-1"`、`"http-2"`、`"http-3"`

#### Scenario: 并发安全

- **WHEN** 1000 个 goroutine 并发调用同一个 `gen.Next()`
- **THEN** 1000 次返回全部唯一
- **AND** 不出现 race detector 报告

#### Scenario: 默认 prefix

- **WHEN** 调用 `rt.NewEntityIDGen("")`
- **THEN** 返回的 `EntityIDGen` 第一次 `Next()` 返回 `"dag-1"`

#### Scenario: 多生成器独立计数

- **WHEN** `genA := rt.NewEntityIDGen("a")`、`genB := rt.NewEntityIDGen("b")`，分别 `Next()` 一次
- **THEN** `genA` 返回 `"a-1"`，`genB` 返回 `"b-1"`
- **AND** 两者计数器互不影响

### Requirement: 声明式同步 DAG 应用装配

`pkg/dag/invocation/app` SHALL 提供泛型应用装配入口，接收 `Codec[T]`、现有 Runtime/App 配置、`[]Unit[T]` 和待加载的 graph ID，并按“创建 App、注册单元、加载图”的顺序构造可调用的 `App[T]`。

装配入口 SHALL 复用 `NewApp`、`RegisterUnits` 与 `LoadGraphID` 的既有语义；不得自动扫描目录、注册未声明的业务单元或引入包级运行时状态。

#### Scenario: 成功装配并同步调用

- **WHEN** 调用方提供有效的 string codec、图目录、实体类型、两个 Unit 和 graph ID `"echo"`
- **THEN** 装配入口 SHALL 返回已注册所给 Unit 且已加载 `"echo"` 图的 `App[string]`
- **AND** 调用方 SHALL 能够直接调用 `Invoke` 执行该图

#### Scenario: 装配失败释放运行时

- **WHEN** App 创建后，任一单元注册或图加载失败
- **THEN** 装配入口 SHALL 关闭已创建的 App Runtime
- **AND** SHALL 返回包含失败阶段上下文的 error

### Requirement: 同步 Invoke 默认关闭 journal

同步 `Invoker.Invoke` 在未显式配置时 SHALL 以 journal 关闭模式执行底层 `StartInstance` / `DrainInstance` / `CommitHop`。调用方 SHALL 能通过 Option 重新启用 journal 以获得 `ListJournal` 可观测性。

#### Scenario: 默认同步路径 ListJournal 为空

- **WHEN** 使用默认 Options 执行同步 `Invoke` 至 `COMPLETED`
- **AND** 调用方在 Forget 之前（或关闭 Forget 时）调用 `ListJournal`
- **THEN** 返回空列表（journal 关闭）或实例已 Forget 而不存在——两种实现择一须在测试中固定默认路径为「journal 关闭」

#### Scenario: 显式开启 journal 可查询

- **WHEN** 调用方启用 journal 且关闭 ForgetOnTerminal
- **AND** `Invoke` 成功完成
- **THEN** `ListJournal` 返回非空条目

