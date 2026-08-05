## MODIFIED Requirements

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

## ADDED Requirements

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
