## Why

同步 DAG 路径（`DrainInstance` → `RunOnce`）每次 hop 全表扫描并推进无关实例，成本随 store 历史总量与并发线性恶化；终态实例永不回收、journal 深拷贝使长跑内存无界。压测显示扫表约占 32% CPU、并发吞吐相对非 DAG 路径约 40× 差距。需要在**不破坏 WAITING / Spawn / JOIN / 幂等**的前提下，让单请求成本与历史 N 解耦，并达到长跑稳态。

## What Changes

- **BREAKING（语义）**：`DrainInstance` 默认改为按指定实例推进（`ProcessOne`），不再循环调用全局 `RunOnce`；`RunOnce` 保留为后台 Tick（超时 + 可选全局推进）。
- Spawn/JOIN：Drain 在需要时**沿 parent→children 边**推进子树，禁止用全表扫描代替子树推进。
- LineStore 增加终态回收能力（`Forget`/`Drop`）；同步 `Invoke` 成功终态默认回收；**WAITING / 未完成父子边禁止回收**。
- CommitHop：热路径保留幂等键与 `spawnedRefs`；全量 journal（含 snapshot 深拷贝）对同步路径默认关闭，可显式开启。
- 规格同步修订 `dag-runtime` / `dag-invocation` 中 Drain、journal、生命周期相关要求与场景。

## Non-goals

- 不追求追平 `daghttpbase` 吞吐；不引入第二套「轻量引擎」。
- 不改 protobuf 契约、不改 RPC transport、不实现持久化 LineStore 后端。
- 本变更不做零拷贝 `GetInstance` 全面审计（可作为后续）；不做 codec 大改。
- 不改变 `dagbridge` 同步 WAITING→500 与 `lab-dagsignal` 异步 WAITING→202 的既有映射语义。

## Capabilities

### New Capabilities

- （无）生命周期与 Drain 语义归入既有 `dag-runtime` / `dag-invocation`。

### Modified Capabilities

- `dag-runtime`：DrainInstance / RunOnce 职责分离；沿边子树推进；Forget 与状态保留规则；CommitHop 与 journal 可选及热幂等/热 spawnedRefs。
- `dag-invocation`：同步 Invoke 默认 Options（ForgetOnTerminal、journal 关）；WAITING 提前返回时不得 Forget。

## Impact

- 代码：`pkg/dag/memory`（drain、engine、linestore）、`pkg/dag` Options/接口、`pkg/dag/invocation` 默认选项；回归 `pkg/dag/memory/...`、invocation 测试、JOIN/spawn 集成测试；基准 `example/daghttpbase` 用于验收吞吐方向。
- 调用方：依赖「Drain 会顺便推进无关实例」的隐式行为将失效（**BREAKING**）；显式依赖 `ListJournal` 非空的同步路径需 `WithJournal(true)`。
- 文档：`docs/benchmarks` 优化分析可在实现后用实测校准（非本变更必交付）。
