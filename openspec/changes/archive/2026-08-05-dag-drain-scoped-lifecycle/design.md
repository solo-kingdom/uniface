## Context

当前 `DrainInstance` 循环调用全局 `RunOnce`：每次 hop 对 `instances` 全表扫描（`ListRunnableInstances` + `ListWaitingTimeouts`），并尝试推进所有 runnable 实例。同步 echo 场景下该路径约占 32% CPU；并发时成本近似 `O(并发 × store 大小)`。终态实例与 journal/execution/entityLocks 从不回收，长跑随历史请求数退化。

压测与分析见 `docs/benchmarks/`。优化目标已定为：**长跑不退化 + 并发可扩展**，且**功能正确性优先于吞吐数字**（WAITING / Spawn / JOIN / 幂等 / Saga 不得回归）。

约束：根模块零依赖；`memory` 为实现载体；规格可修订；不引入第二套引擎。

## Goals / Non-Goals

**Goals:**

1. `DrainInstance(ref)` 单次成本与无关实例数解耦（默认 `ProcessOne` + 必要时沿边推子树）。
2. `RunOnce` 明确为后台 Tick；超时扫描不塞进单实例 Drain 的热路径。
3. 同步成功终态可回收（Forget），WAITING 与未完成父子边禁止回收 → 内存稳态 ≈ in-flight。
4. journal 深拷贝不再是同步热路径必付成本；关 journal 时幂等与 JOIN spawned 查询仍正确。
5. 既有正确性场景（echo、WAITING 提前返回、spawn+JOIN、CommitHop 幂等、崩溃重试语义在 memory 范围内）保持可测通过。

**Non-Goals:**

- 追平 `daghttpbase`；零拷贝 Get 全面改造；持久化 store；改 RPC/dagbridge HTTP 映射。

## Decisions

### D1：Drain 默认 ProcessOne，RunOnce 降为 Tick

- **选择**：`DrainInstance` 循环内调用 `processInstance(ref)`（及 D2 子树），**不再**调用全局 `RunOnce`。`RunOnce` 保留：先处理超时 waiting，再推进所有 runnable（供 worker / lab）。
- **理由**：Drain 的名字与 Invoker 契约都是「排空指定实例」；用世界 tick 实现是架构错位，也是并发二次方的根因。
- **替代**：仅 opt-in fast path → 默认路径仍错，拒绝。`RunOnce(scope)` 折中 → API 更糊，若实现便利可作为内部形态，对外语义仍以「Drain≠Tick」为准。
- **正确性**：终止条件不变（终态 / WAITING / ctx / hop 上限）。场景断言从「RunOnce 次数」改为「调度步数 / ProcessOne 次数」。

### D2：Spawn/JOIN 沿边扩展（2c），禁止全表代替子树

- **选择**：当目标实例处于 JOIN，或本步刚产生 spawned 子实例且子实例仍为 runnable 时，Drain **仅**沿 parent→children 边（静态 barrier 的 child id、动态 barrier 的 correlation 前缀匹配子、journal/热字段中的 `spawnedRefs`）调用 `ProcessOne(child)`，可按 hop 预算计入同一 Drain 上限。
- **理由**：今日 JOIN「能跑通」依赖世界 tick 误推进孩子；纯 2b（调用方自管孩子）破坏现有同步 fan-out；厚 2a（再 RunOnce）把 O(store) 请回。
- **正确性规则**：
  - JOIN 仍只**读**孩子状态；推进孩子不得改变 JOIN 的 fail/ready 策略。
  - 孩子进入 WAITING 时：父 Drain 不得因孩子 WAITING 而忙等；父若因此无法就绪，按 hop 上限或返回当前状态的既有规则处理（不得死循环空转）。
  - `WithDrainChildren(false)` 作为逃逸 Hatch（可选，本变更可实现）：关闭后 Drain 不推孩子，调用方/Tick 负责——须在文档标明。
- **替代**：纯 2b → 迁移成本过高，作 Hatch 而非默认。

### D3：Forget 与状态保留表

- **选择**：`LineStore`（及 Engine 封装）提供 `ForgetInstance(ref)`（名称以实现为准），删除该实体的 instance/snapshot/saga/journal/相关 executions/signals 条目，并尽力清理 `entityLocks` 槽位。
- **保留规则（正确性硬约束）**：

  | 状态 | 自动 Forget |
  |------|-------------|
  | RUNNING / COMPENSATING | 禁止 |
  | WAITING | **禁止**（异步契约） |
  | COMPLETED（同步 Invoke 默认） | 允许且默认执行 |
  | FAILED / COMPENSATED / CANCELLED | 默认可配；建议与 COMPLETED 同策略或 `WithRetainOnFailure` |
  | 仍被未终态父 JOIN 引用的孩子 | **禁止**（级联：仅当父 Forget 或父已终态且策略允许时删子） |

- **Invoker**：成功读到终态 snapshot 后，若 Options 启用 `ForgetOnTerminal`（同步默认 true），对**已终态**根实例执行 Forget（含子树级联策略见上）。WAITING 返回路径 **MUST NOT** Forget。
- **替代**：TTL GC → 可后续加；本变更先做显式 Forget + 默认同步开，避免时间窗歧义。

### D4：热幂等 + 热 spawnedRefs；全量 journal 默认同步关

- **选择**：
  1. 每实例维护 `committedKeys`（idempotencyKey+kind 或等价）与 `spawnedRefs` 热字段；`CommitHop` 无论 journal 开关都必须更新它们并原子提交实例字段。
  2. 全量 `LineJournalEntry`（含 `OutputSnapshot` 深拷贝）由 `Options.EnableJournal`（或 `DisableJournal`）控制；**同步 Invoke 默认 journal 关闭**。
  3. journal 开启时：行为兼容现状（含多 spawn 的 `spawned_refs` 条目）；JOIN 动态 barrier **优先读热 `spawnedRefs`**，journal 仅作观测/兼容。
- **理由**：profile 中 CommitHop/clone 占显著内存；裸关 journal 会破坏幂等与 `ListSpawnedFromJournal`。
- **正确性**：
  - 重复 `CommitHop` 同 key → 仍幂等 no-op（走热键，不依赖扫 journal）。
  - `GetExecution` COMMITTED 短路路径保持。
  - `ListJournal` 在 journal 关闭时返回空切片，不得 panic；依赖非空 journal 的调用方须显式开启。
- **替代**：仅瘦 journal（不存 snapshot）→ 可作为 journal=on 时的实现优化，不替代默认同步关。

### D5：状态分桶（running/waiting）作为 RunOnce 配套，可同变更后半段落地

- **选择**：为 `ListRunnableInstances` / `ListWaitingTimeouts` 维护分桶或等价索引，使 Tick 成本 O(running/waiting) 而非 O(全表)。在 D1 落地后，Drain 热路径已不依赖 List；分桶主要服务 `RunOnce` 与长跑中残留扫描。
- **理由**：目标含长跑；仅改 Drain 不够覆盖后台 Tick。
- **顺序**：先 D1–D4（正确性与同步路径），再分桶（降低 Tick 成本）；若工期紧，分桶可列为 tasks 后段但不得省略验收「Forget 后 map 不涨」。

### D6：Options 默认值（同步友好）

建议（名称可微调）：

| Option | 引擎/Store 默认 | 同步 Invoker 注入 |
|--------|-----------------|-------------------|
| Drain 子树沿边 | true | true |
| EnableJournal | true（底层兼容）或 false | **false** |
| ForgetOnTerminal | false（底层安全） | **true** |
| RetainOnFailure | false | false（可开） |

底层 Engine 默认偏保守（不自动删、可保留 journal）；Invoker/App 同步路径显式注入「关 journal + 终态 Forget」。lab-dagsignal 等异步入口不走 Invoker 默认同步包，或显式 `ForgetOnTerminal=false`、按需开 journal。

## Risks / Trade-offs

- **[BREAKING] 依赖「Drain 推进无关实例」的隐式行为失效** → Mitigation：规格与 CHANGELOG 写明；JOIN 由 D2 覆盖；提供 `RunOnce` Tick 与可选 `WithDrainChildren(false)` 文档。
- **[正确性] Forget 误删 WAITING / JOIN 孩子** → Mitigation：硬编码禁止表 + 单测（dagsignal 路径、父未完成删子必须失败或 no-op）。
- **[正确性] 关 journal 后幂等/JOIN 回归** → Mitigation：热键与热 spawnedRefs 先于开关落地；`TestCommitHopIdempotent`、多 spawn JOIN 集成测试在 journal off 下必跑。
- **[正确性] 孩子 WAITING 导致父 Drain 空转撞 hop 上限** → Mitigation：文档说明；子 WAITING 时父应返回可观测状态或错误，不得 spin；集成测试覆盖。
- **[性能] 预期吞吐提升依赖实测** → Mitigation：以 `example/daghttpbase` 对照为方向验收，不写死绝对 QPS 门槛；验收「Burst 下 store 实例数不随完成请求累积」。
- **[迁移] 测试断言 RunOnce 次数** → Mitigation：同步改 `engine_drain_test` 与规格场景。

## Migration Plan

1. 落地热幂等/热 spawnedRefs（行为兼容，journal 仍开）。
2. 改 Drain→ProcessOne + 沿边（规格同步）；全量回归 memory + invocation。
3. 加 Forget API 与保留规则测试；Invoker 默认同步选项。
4. 默认同步关 journal；journal off 矩阵测试。
5. 分桶优化 RunOnce；基准对照。
6. 回滚：Options 可强制 `EnableJournal=true`、`ForgetOnTerminal=false`；极端时可临时 `Drain` 回退调用 `RunOnce` 的兼容开关（若实现，须标 deprecated，默认关）。

## Open Questions

- 失败终态默认 Forget 还是短留：建议默认 Forget，与 COMPLETED 一致，提供 `WithRetainOnFailure(true)`。（若无异议按此实现）
- `WithDrainChildren(false)` 是否本变更必做：建议做（小开关、正确性逃逸），tasks 可标可选。
- 分桶与 Drain 是否拆成两次发布：倾向同变更内后段任务一次交付，避免 Tick 长跑漏洞遗留。
