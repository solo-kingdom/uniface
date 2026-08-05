## Why

`App` 的装配过程已经具有明确的生命周期节点，但调用方必须在示例或业务代码中重复记录
“App 创建、单元注册、图加载”日志。此方式会遗漏手动 API 调用路径，并可能使日志内容与实际装配
状态偏离。

需要由 `pkg/dag/invocation/app` 在成功完成状态变更时提供可选、统一的诊断日志能力，使应用
使用者无需复制生命周期日志逻辑。

## What Changes

- 为 `App` / `Runtime` 增加可选的结构化生命周期事件 hook。
- 提供基于标准库 `log.Logger` 的调试日志选项，将生命周期事件输出为中文诊断日志。
- 在 App 创建、compute unit 注册、图加载成功后触发相应事件。
- 保持默认静默；未配置 hook 或调试 logger 时不产生日志输出。
- 更新 `daghttp` 示例，使用 App 提供的调试日志选项并删除重复的手写装配日志。

## Capabilities

### New Capabilities

- `app-lifecycle-observability`: 为请求式泛型 DAG App 提供可选生命周期事件与调试日志。

### Modified Capabilities

- `typed-dag-app`: 扩展 App 创建与单元注册的可观察生命周期行为。

## Impact

- 受影响代码：`pkg/dag/invocation/app` 的 Option、`App`、`Runtime`、装配与图加载逻辑，
  以及 `example/daghttp`。
- 公开 API：新增可选配置 API；既有 `NewApp`、注册和加载行为保持兼容。
- 依赖：仅使用标准库 `log`，根模块仍无第三方依赖。

## Non-goals

- 不引入日志级别框架、全局 logger 或包级状态。
- 不记录 DAG 执行过程、请求 payload 或业务函数内部日志。
- 不改变装配失败、资源关闭和注册回滚语义。
