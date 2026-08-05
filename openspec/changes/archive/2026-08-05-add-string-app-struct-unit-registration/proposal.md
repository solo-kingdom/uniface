## Why

`StringApp.RegisterUnit` 将单元标识和函数拆为固定位置参数，新增单元元数据时会破坏调用签名，也不便于集中声明和注册一组计算单元。需要以结构化定义承载单元信息，并支持批量注册以减少启动装配样板。

## What Changes

- **BREAKING** 将 `StringApp.RegisterUnit(unitID string, fn StringFunc) error` 改为接收结构化单元定义。
- 新增公开的 string 单元定义结构，至少包含单元 ID 与对应的 `StringFunc`。
- 新增列表注册入口，使调用方可一次注册多个 string compute unit。
- 保持单个单元注册失败时自动关闭底层 Runtime 的资源安全语义，并明确批量注册发生失败时的行为。

## Capabilities

### New Capabilities

- 无。

### Modified Capabilities

- `dag-invocation`: 调整 `StringApp` 的 string compute unit 注册 API，支持结构化定义与批量注册。

## Non-goals

- 不改变 `app.Runtime.RegisterStringUnit` 的既有 API。
- 不引入新的计算单元类型、图加载规则或业务单元。
- 不为批量注册提供事务性回滚已成功注册单元的能力。

## Impact

- 受影响代码：`pkg/dag/invocation/app` 的 `StringApp`、相关测试及调用示例。
- 受影响 API：现有 `StringApp.RegisterUnit` 调用方需要迁移至结构化单元定义，并可选择使用新的列表注册入口。
- 不新增外部依赖。
