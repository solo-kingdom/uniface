# dag-runtime Specification

## Purpose
TBD - created by archiving change add-dag-engine. Update Purpose after archive.
## Requirements
### Requirement: Engine 实例生命周期

`Engine` SHALL 提供 `StartInstance`、`GetInstance`、`CancelInstance`。`CancelInstance` SHALL 将实例置为 `CANCELLED` 并拒绝后续 hop。

#### Scenario: 查询实例

- **WHEN** 调用 `GetInstance` 传入有效 `EntityRef`
- **THEN** 返回当前 `EntityInstance` 与可查询 journal

#### Scenario: 取消后拒绝执行

- **WHEN** 实例 `status` 为 `CANCELLED`
- **THEN** Scheduler 不再调度该实例的新 hop

### Requirement: ExecutionRecord 幂等键

系统 SHALL 为每个 hop 创建 `ExecutionRecord`，幂等键 `idempotency_key = hash(entity_id, node_id, input_sequence)`。同一幂等键至多一条 `COMMITTED` 记录。`attempt` 递增 SHALL 持久化至 store，优先使用单元级 `RetryPolicy`。

#### Scenario: 重复调度已提交 hop

- **WHEN** Scheduler 调度 hop 时发现同 `idempotency_key` 已有 `COMMITTED` ExecutionRecord
- **THEN** 跳过 Execute，使用 `AdvanceInstanceNode` 或等价操作确保 `current_node_id` 与已提交路由一致

#### Scenario: 崩溃后安全重试

- **WHEN** ExecutionRecord 为 `RUNNING` 且无对应 committed journal
- **THEN** Scheduler 允许重新调用 `Execute`，`attempt` 递增并持久化，直至 `CommitHop` 成功或 attempt 耗尽

### Requirement: CommitHop 原子提交

`CommitHop` SHALL 在同一事务（或等价原子操作）内完成：更新 `EntityInstance`（sequence、snapshot、current_node）、维护每实例热幂等键集合、维护热 `spawnedRefs`（若本 hop 产生 spawn）、push `SagaState` stack，以及在 `COMPENSATION_COMMITTED` 时 pop saga 栈顶帧。

当 journal 启用时，`CommitHop` SHALL 同时追加 `LineJournalEntry`（行为兼容既有字段，含可选 `OutputSnapshot`）。当 journal 关闭时，`CommitHop` SHALL NOT 追加 journal 条目，且 SHALL NOT 因关闭 journal 而跳过热幂等键或热 `spawnedRefs` 的更新。

重复提交相同 `IdempotencyKey` 与 `JournalKind` 时，`CommitHop` SHALL 保持幂等（no-op 或等价），该判定 SHALL 基于热幂等键（不得仅依赖扫描 journal）。

#### Scenario: 提交前实例不可见推进

- **WHEN** `Execute` 已返回 mutation 但 `CommitHop` 尚未完成
- **THEN** `EntityInstance.sequence` 保持不变

#### Scenario: 提交后 journal 与实例一致

- **WHEN** journal 启用且 `CommitHop` 成功
- **THEN** journal 中对应条目的 `output_snapshot.sequence`（若存在）等于实例当前 `sequence`

#### Scenario: journal 关闭时仍幂等

- **WHEN** journal 关闭
- **AND** 对同一 `IdempotencyKey` 与 `JournalKind` 连续调用两次 `CommitHop`
- **THEN** 第二次调用不改变实例 `sequence`
- **AND** 不产生额外副作用（无双倍 spawn、无重复状态迁移）

#### Scenario: journal 关闭时 ListJournal 为空

- **WHEN** journal 关闭且实例已成功提交若干 hop
- **THEN** `ListJournal` 返回空列表且 error 为 nil

### Requirement: ComputeUnit 类型契约

调度 `COMPUTE` 节点前，系统 SHALL 校验 `EntitySnapshot.type_key` 等于 `ComputeUnitDef.input_type_key`。`update` mutation 产出的 `type_key` SHALL 属于 `output_type_keys`（非空时）且通过 `compatible_inputs` 校验，或为合法 `spawn`。

`ComputeUnitDef` SHALL 支持可选的 `implementation` oneof 字段承载声明式 unit 配置（首期 `HttpUnit`，详见 `dag-units` capability）。Registry 解析 unit 实现 SHALL 遵循以下顺序：

1. 若 `implementation` 非空：基于配置构造声明式适配器（如 HttpUnit 适配器），返回
2. 否则查进程内 Go 注册（`RegisterComputeUnitImpl`），返回
3. 两者皆无：返回错误

#### Scenario: 输入类型不匹配被拒绝

- **WHEN** snapshot `type_key` 与 unit `input_type_key` 不一致
- **THEN** 返回 `ErrTypeMismatch`，不调用 `Execute`

#### Scenario: 输出类型不匹配被拒绝

- **WHEN** `update` snapshot 的 `type_key` 不在 `output_type_keys` 中
- **THEN** 返回 `ErrTypeMismatch`，不写入 journal

#### Scenario: 声明式实现优先于 Go 注册

- **WHEN** `ComputeUnitDef{unit_id: "x", implementation: {http: {...}}}` 已注册
- **AND** 调度对应 COMPUTE 节点请求 `GetComputeUnitImpl("x")`
- **THEN** 返回基于 HttpUnit 配置构造的适配器，不查询 `unitImpls` map

#### Scenario: 无 implementation 回退 Go 注册

- **WHEN** `ComputeUnitDef{unit_id: "lab.echo"}` 无 `implementation`
- **AND** `RegisterComputeUnitImpl("lab.echo", &echoUnit{})` 已执行
- **THEN** `GetComputeUnitImpl("lab.echo")` 返回 `echoUnit` 实例

### Requirement: SideEffectClass 一期约束

系统 SHALL 支持 `SIDE_EFFECT_NONE` 与 `SIDE_EFFECT_IDEMPOTENT`。`SIDE_EFFECT_EXTERNAL` SHALL 返回 `ErrUnsupportedSideEffect`。

#### Scenario: IDEMPOTENT 要求业务幂等

- **WHEN** unit 标记为 `SIDE_EFFECT_IDEMPOTENT` 且 Execute 因崩溃被调用两次
- **THEN** 框架保证至多一次 `COMMITTED`；业务外部副作用须通过幂等键去重

### Requirement: 黄金路径集成测试

内存 MVP SHALL 提供集成测试，覆盖：Start → COMPUTE → WAIT → COMPUTE（含崩溃重试）→ Spawn → JOIN → TERMINAL SUCCESS。

#### Scenario: charge 崩溃重试无重复提交

- **WHEN** 集成测试在 charge 节点第一次 Execute 后模拟崩溃
- **AND** 重启 Scheduler 后重试
- **THEN** 仅存在一条 charge 的 `NODE_COMMITTED` journal，sequence 连续无跳号

### Requirement: 同实例 hop 串行

`Engine` SHALL 对同一 `entity_id` 的 `RunOnce` hop 处理与 `DeliverSignal` 互斥串行，防止并发双次 `Execute`。

#### Scenario: 并发 RunOnce 不双次 Execute

- **WHEN** 两个 goroutine 同时对同一 `entity_id` 调用 `RunOnce`
- **THEN** 同一 hop 的 `Execute` 至多产生一条 `COMMITTED` journal

### Requirement: ErrNoTransition 实例失败

当 Scheduler 在 COMPUTE、JOIN 或 advance 路径收到 `ErrNoTransition`，系统 SHALL 将实例 `status` 置为 `FAILED`，`current_node_id` 保持当前节点，并 SHALL 写入带 `failure_reason` 的 journal 条目。系统 SHALL NOT 无限重试该 hop。

#### Scenario: 条件路由全部未命中

- **WHEN** COMPUTE 节点所有 transition 条件均为 false
- **THEN** 实例 `status` 变为 `FAILED`，无新的 `NODE_COMMITTED` 成功推进

#### Scenario: 失败后不再调度

- **WHEN** 实例因 `ErrNoTransition` 变为 `FAILED`
- **THEN** 后续 `RunOnce` 不再对该实例调用 `Execute`

### Requirement: 单元级 RetryPolicy

调度 COMPUTE 节点时，系统 SHALL 优先使用 `ComputeUnitDef.retry_policy.max_attempts`；为 0 时 fallback 至 `Engine` 全局 `DefaultRetryPolicy`。`attempt` 递增 SHALL 持久化至 store。

#### Scenario: 单元级 max_attempts 生效

- **WHEN** unit `retry_policy.max_attempts` 为 5，全局默认为 3
- **AND** Execute 连续失败
- **THEN** 第 5 次失败后才返回错误，attempt 持久化为 5

#### Scenario: 单元级为 0 使用全局默认

- **WHEN** unit `retry_policy.max_attempts` 为 0
- **THEN** 使用 `DefaultRetryPolicy.max_attempts`

### Requirement: 多 spawn journal 记录

当 mutation 包含多个 `SpawnSpec`，系统 SHALL 在热 `spawnedRefs` 中记录全部子实例引用。当 journal 启用时，`CommitHop` SHALL 同时在 journal 中记录全部 `spawned_refs`，且 `spawned_ref`（单数）SHALL 等于 `spawned_refs[0]` 以保持兼容。

JOIN 动态 barrier 解析 SHALL 优先使用热 `spawnedRefs`（不得在 journal 关闭时因 `ListSpawnedFromJournal` 为空而失败）。

#### Scenario: 三个子实例全部记入 journal

- **WHEN** spawn mutation 创建 3 个子实例
- **THEN** 该父实例热 `spawnedRefs` 长度为 3

#### Scenario: journal 启用时三个子实例记入 journal

- **WHEN** journal 启用且 spawn mutation 创建 3 个子实例
- **THEN** journal 条目 `spawned_refs` 长度为 3

#### Scenario: journal 关闭时 JOIN 仍可解析 spawned 子实例

- **WHEN** journal 关闭
- **AND** 父实例 spawn 出子实例后进入 JOIN
- **THEN** JOIN 动态 barrier 仍能枚举全部 spawned 子实例并按其终态判定就绪

### Requirement: Engine 实例排空 DrainInstance

`Engine` SHALL 提供 `DrainInstance(ctx, ref, opts...)`，对指定实例循环执行**作用域内调度步**直至满足终止条件或 `ctx` 取消或 hop 上限耗尽。

默认作用域调度步 SHALL：

1. 推进 `ref` 自身一次（等价于对该实例调用调度器 `processInstance`）；
2. 当该实例需要子实例进展才能继续（例如处于 JOIN，或本步产生仍为 runnable 的 spawned 子实例）时，**仅沿 parent→children 边**推进相关子实例，SHALL NOT 通过全表枚举无关实例来完成排空。

`DrainInstance` SHALL NOT 默认调用全局 `RunOnce`（全表超时扫描 + 全表 runnable 推进）。全局推进由 `RunOnce` 承担。

终止条件：

- 实例 `status` 为终态（`COMPLETED`、`FAILED`、`COMPENSATED`、`CANCELLED`）→ 返回当前 `EntityInstance`，`error` 为 nil。
- 实例 `status` 为 `WAITING` → 返回当前 `EntityInstance`，`error` 为 nil（阻塞于外部信号，不再空转调度）。

hop 上限 SHALL 由实例所属 `GraphSpec` 节点数乘以可配置系数推导，并受绝对硬顶约束；达上限仍未满足终止条件时 SHALL 返回 `ErrDrainExceeded`。沿边推进子实例所消耗的调度步 SHALL 计入同一 hop 预算（或实现定义的等价预算），且 MUST 防止在子实例 `WAITING` 时对父实例忙等空转。

`ctx` 取消时 SHALL 返回 `ctx.Err()` 与当前可查到的实例快照（若存在）。

#### Scenario: echo 图同步排空至 COMPLETED

- **WHEN** 调用方对 echo 图实例执行 `StartInstance` 后立即 `DrainInstance`
- **THEN** 返回的实例 `status` 为 `COMPLETED`
- **AND** 内部作用域调度步次数大于 1 且不超过推导 hop 上限
- **AND** 排空过程中不依赖对其它无关实体的调度

#### Scenario: WAITING 实例提前返回

- **WHEN** 实例在排空过程中进入 `WAITING` 且未收到信号
- **THEN** `DrainInstance` 返回该实例且 `error` 为 nil
- **AND** 不再继续对该实例做作用域调度步

#### Scenario: spawn 与 JOIN 沿边排空

- **WHEN** 父实例在同步 `DrainInstance` 中 spawn 子实例并到达 JOIN
- **AND** 子实例为纯计算图且可排空至终态
- **THEN** 同一次 `DrainInstance(parent)` 在 hop 上限内使父实例越过 JOIN（或到达其终态）
- **AND** 不通过对 store 全表 `ListRunnableInstances` 扫描无关实例完成

#### Scenario: hop 上限耗尽

- **WHEN** 实例在 hop 上限内既未终态也未进入 `WAITING`（例如路由环或调度 bug）
- **THEN** 返回 `ErrDrainExceeded`
- **AND** `errors.Is(err, ErrDrainExceeded)` 为真

#### Scenario: 上下文取消

- **WHEN** `DrainInstance` 执行期间 `ctx` 被取消
- **THEN** 返回 `context.Canceled` 或 `context.DeadlineExceeded`

### Requirement: RunOnce 作为全局 Tick

`Engine` SHALL 继续提供 `RunOnce(ctx)`（或等价 Tick API），用于：

1. 扫描并处理已到期的 WAITING 超时；
2. 推进当前所有 runnable 实例（RUNNING / COMPENSATING）。

`RunOnce` SHALL NOT 被定义为 `DrainInstance` 的唯一或默认实现方式。后台 worker 与需要全局推进的调用方 SHALL 使用 `RunOnce`；同步排空指定实例 SHALL 使用 `DrainInstance`。

实现 SHOULD 使 `ListRunnableInstances` / `ListWaitingTimeouts` 的成本与 runnable/waiting 集合大小相关，而非与已终态历史实例总数线性相关（例如状态分桶索引）。

#### Scenario: RunOnce 推进超时 WAITING

- **WHEN** 存在已过 deadline 的 WAITING 实例且配置了超时目标节点
- **AND** 调用方执行 `RunOnce`
- **THEN** 该实例按超时转移规则被推进

#### Scenario: Drain 不替代超时扫描

- **WHEN** 仅对另一无关实例调用 `DrainInstance`
- **THEN** 系统 SHALL NOT 保证顺便处理全表 WAITING 超时

### Requirement: 实例 Forget 与保留规则

系统 SHALL 提供从 LineStore 移除指定实体记录的能力（`ForgetInstance` 或等价命名），清除该实体的实例、snapshot、saga、journal（若有）、相关 execution/signal 幂等条目，并避免为已 Forget 实体永久泄漏每实体锁槽位。

自动或调用方触发的 Forget SHALL 遵守：

- `WAITING`、`RUNNING`、`COMPENSATING`：SHALL NOT Forget；
- 仍被未终态父实例 JOIN/barrier 引用的子实例：SHALL NOT Forget；
- `COMPLETED` / `FAILED` / `COMPENSATED` / `CANCELLED`：允许 Forget（具体默认策略由 Options / Invoker 决定）。

对禁止 Forget 的目标调用 Forget 时，实现 SHALL 返回错误或 no-op 且不删除记录（行为须一致且可测）。

#### Scenario: 终态实例可被 Forget

- **WHEN** 实例状态为 `COMPLETED`
- **AND** 调用方执行 Forget
- **THEN** 后续 `GetInstance` 返回 `ErrInstanceNotFound`（或等价）

#### Scenario: WAITING 禁止 Forget

- **WHEN** 实例状态为 `WAITING`
- **AND** 调用方执行 Forget
- **THEN** 实例记录仍存在
- **AND** 后续 `DeliverSignal` 仍可作用于该实例

#### Scenario: 未完成父引用的孩子禁止 Forget

- **WHEN** 父实例未终态且 JOIN 仍引用某孩子
- **AND** 调用方对该孩子执行 Forget
- **THEN** 孩子记录仍存在（或 Forget 失败）
- **AND** 父实例后续 JOIN 检查不因孩子被删而错误成功

### Requirement: journal 启用开关

系统 SHALL 通过 Options（或等价配置）支持启用/关闭全量 journal 追加。journal 关闭时，观测 API `ListJournal` 返回空；幂等、spawn 枚举与实例状态推进 SHALL 仍正确（见 CommitHop 与多 spawn 要求）。

#### Scenario: 开关不影响 Compute 提交后的实例可见状态

- **WHEN** journal 关闭
- **AND** 计算 hop 成功提交
- **THEN** `GetInstance` / `GetSnapshot` 反映提交后的 node、sequence 与 payload

