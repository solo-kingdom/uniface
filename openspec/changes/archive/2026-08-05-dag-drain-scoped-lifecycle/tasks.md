## 1. Options 与热路径数据结构

- [x] 1.1 在 `pkg/dag/options.go` 增加 `EnableJournal` / `ForgetOnTerminal` / `DrainChildren`（或等价命名）及 `With*` 构造函数；明确底层默认值（偏保守）与文档注释
- [x] 1.2 在 `memory` 的 `instanceRecord` 增加热幂等键集合与热 `spawnedRefs`；`CommitHop` 无论 journal 开关均更新二者
- [x] 1.3 `CommitHop` 幂等判定改为走热键；补充/调整 `TestCommitHopIdempotent` 覆盖 journal on/off
- [x] 1.4 Spawn 路径写入热 `spawnedRefs`；JOIN 动态 barrier 优先读热字段；journal off 下跑通多 spawn JOIN 相关测试

## 2. journal 开关

- [x] 2.1 `LineStore` 支持按 Engine/Options 关闭 journal 追加（跳过 `LineJournalEntry` 与 entry 用 snapshot 深拷贝）
- [x] 2.2 `ListJournal` 在关闭时返回空切片；新增测试锁定该行为
- [x] 2.3 journal on 时保持多 spawn `spawned_refs` journal 兼容场景

## 3. Drain 作用域推进（正确性核心）

- [x] 3.1 实现 `ProcessOne` / `drainStep`：只调度指定 ref；复用现有 `Scheduler.processInstance` 与 `lockEntity`
- [x] 3.2 改写 `DrainInstance`：循环作用域步，移除默认 `RunOnce`；更新 `engine_drain_test` 场景断言（调度步而非 RunOnce 次数）
- [x] 3.3 实现沿边子树推进（JOIN barriers / 热 spawnedRefs / correlation 前缀）；计入 hop 预算；禁止子 WAITING 时父忙等
- [x] 3.4 新增/加固集成测试：纯 echo 无关实例并存时 Drain 不影响他人；spawn+JOIN 单次 Drain(parent) 可完成；子 WAITING 不死循环
- [x] 3.5 （可选）实现 `WithDrainChildren(false)` 逃逸 Hatch 与单测

## 4. RunOnce Tick 与分桶

- [x] 4.1 确认 `RunOnce` 文档与行为为全局 Tick（超时 + 全 runnable）；与 Drain 职责分离的单测
- [x] 4.2 为 running/waiting 维护分桶或等价索引；`ListRunnableInstances` / `ListWaitingTimeouts` 不再全表扫 closed
- [x] 4.3 状态迁移（Create/CommitHop/SetWaiting/UpdateStatus/Forget）同步维护分桶；race 测试下回归

## 5. Forget 与保留规则

- [x] 5.1 实现 `ForgetInstance`（清 instance/snapshot/saga/journal/相关 execution/signal，清理 entityLocks）
- [x] 5.2 强制保留：WAITING / RUNNING / COMPENSATING / 被未终态父引用的孩子 → Forget 失败或 no-op（行为固定并测）
- [x] 5.3 级联策略：父终态 Forget 时按规则处理孩子；补充单测防 JOIN 误删

## 6. Invoker 默认同步策略

- [x] 6.1 `Invoker.Invoke` 默认注入：journal 关 + 终态 ForgetOnTerminal；允许 Option 覆盖
- [x] 6.2 WAITING 返回与 Drain 错误路径禁止 Forget；成功终态后 Forget；结果拷贝仍完整
- [x] 6.3 更新 `pkg/dag/invocation` 测试；确认 `lab-dagsignal` / 异步路径不误开 Forget（显式关闭或绕开默认同步包）
- [x] 6.4 `App[T]` / memory Runtime 构造路径透传 Options，避免默认被底层保守值覆盖丢失

## 7. 回归与性能验收

- [x] 7.1 `go test -race ./pkg/dag/memory/... ./pkg/dag/invocation/...` 全绿
- [x] 7.2 正确性矩阵：journal on/off × Forget on/off × echo / WAITING / spawn+JOIN / CommitHop 幂等
- [x] 7.3 长跑不退化：Burst 或循环 Invoke 后 store 实例数不随已完成请求累积（Forget 默认开）
- [x] 7.4 对照 `example/daghttpbase` 基准：方向对齐（顺序延迟下降、并发 req/s 上升）；记录数字到测试日志或简短笔记，不设绝对 QPS 门槛
- [x] 7.5 （可选）cpu profile 抽查 `ListRunnableInstances` 在同步 Drain 路径占比显著下降
