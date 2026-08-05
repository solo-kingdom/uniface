## Context

`StringApp` 已把 `Runtime.RegisterStringUnit` 所需的实体类型键封装起来，但其 `RegisterUnit(unitID, fn)` 仍使用固定位置参数。当前示例和测试需多次调用该方法，无法将单元清单作为一个值传递或复用。

底层 `Runtime.RegisterStringUnit` 继续保留现有低层 API；本变更仅调整面向 string 场景的 `StringApp` 门面。

## Goals / Non-Goals

**Goals:**

- 用公开结构体表示一个 string compute unit，便于未来扩展其配置。
- 使 `StringApp` 可一次接收一组单元定义进行注册。
- 维持注册错误时关闭 Runtime 的既有资源安全语义。
- 明确批量操作失败时的已注册单元状态。

**Non-Goals:**

- 不修改 `Runtime.RegisterStringUnit` 的参数或行为。
- 不新增批量操作的预校验、事务或已注册单元回滚。
- 不支持混合 string 以外 payload 类型的单元定义。

## Decisions

### 使用 `StringUnit` 作为公开值对象

定义 `StringUnit`，包含 `ID string` 与 `Func StringFunc`。`StringApp.RegisterUnit` 改为接收一个 `StringUnit`，使单个注册的调用与列表元素拥有相同表示形式。

选择该命名是因为它与底层 `ComputeUnit` 概念对应，同时限定在 string 门面的适用范围。未选择匿名结构体或两个并行切片，因为它们不便于复用、可读性较差，且无法自然扩展字段。

### 使用切片参数提供批量入口

新增 `RegisterUnits(units []StringUnit) error`。调用方可直接传递配置构建出的列表，也可用字面量集中声明。单项注册由 `RegisterUnit(unit StringUnit)` 实现，批量入口按输入顺序逐项委托，以保持单一注册逻辑和错误处理的一致性。

未选择仅使用可变参数，因为本次目标是支持列表注册；切片签名无需调用方展开已有列表。也不以 `RegisterUnit([]StringUnit)` 重载，因为 Go 不支持方法重载，且会损失单项调用的清晰性。

### 失败时停止、关闭且不回滚

`RegisterUnits` 遇到第一个错误即停止，关闭底层 Runtime 后返回该错误。此前成功注册的单元不回滚；Runtime 关闭后不再可用，调用方必须创建新的 `StringApp` 重试。这延续单项注册的 fail-closed 语义，且避免为内存注册表引入未定义的删除与回滚契约。

## Risks / Trade-offs

- [破坏既有调用方编译] → 更新仓库内示例与测试，并在 API 文档和变更规格中标为 BREAKING。
- [批量部分成功让状态难以推断] → 首次错误后立即关闭 Runtime；文档明确不提供回滚和继续使用。
- [结构字段未来扩展] → 采用命名字段的公开结构体，新增字段不改变现有调用方式。

## Migration Plan

1. 将现有 `RegisterUnit("id", fn)` 调用迁移为 `RegisterUnit(StringUnit{ID: "id", Func: fn})`。
2. 对同一启动流程中的多项注册，构造 `[]StringUnit` 并调用 `RegisterUnits`。
3. 覆盖单项成功、批量成功、批量中途失败并关闭 Runtime 的测试。

该变更为编译期 API 迁移，不涉及部署数据或持久化状态。回滚时恢复旧方法签名，并将调用点改回两个位置参数。
