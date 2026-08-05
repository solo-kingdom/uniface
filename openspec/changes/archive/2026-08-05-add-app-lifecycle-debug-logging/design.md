## Context

`pkg/dag/invocation/app` 已提供 `NewApp`、`RegisterUnit(s)` 与 `LoadGraph*`，`Assemble` 只组合这些
公开操作。当前 `example/daghttp` 在组合完成后手写装配日志，既无法覆盖手动调用 API 的应用，也会因
重新计算业务单元列表而脱离真实注册结果。

根模块保持零第三方依赖，不使用全局状态；现有 `Option` 以 `Runtime` 为配置承载体。

## Goals / Non-Goals

**Goals:**

- 在 App 创建、单元注册和图加载成功时产生一致、可选的生命周期事件。
- 允许以标准库 `log.Logger` 输出稳定的中文调试日志。
- 让 `Assemble` 与逐步手动装配具有相同的观测行为。
- 未配置观察器时不改变现有输出、控制流或性能特征。

**Non-Goals:**

- 不提供日志级别、日志轮转、结构化日志后端或全局默认 logger。
- 不观测 Invoke 的执行细节、payload 内容或业务函数。
- 不变更运行时失败关闭、注册顺序和图加载规则。

## Decisions

### 以结构化事件为底层 API，并提供 logger 适配选项

新增 `LifecycleEvent`（事件名称、实体类型、schema 版本、单元 ID、图 ID、图文件路径）与
`LifecycleHook func(LifecycleEvent)`。`WithLifecycleHook` 将 hook 配置到 Runtime；
`WithDebugLogger(*log.Logger)` 将同一事件格式化为中文 `Printf` 日志。

相比仅暴露 `WithDebugLogger`，结构化 hook 可被指标、trace 或测试复用，而不要求调用方解析文本。
相比直接在包内使用标准 logger，显式注入保持库默认静默，也允许调用方控制输出位置与前缀。

多个 hook SHALL 按 Option 配置顺序执行，方便调试日志与自定义观测并存。

### 在成功完成状态变更后同步发布事件

- `NewApp` 在实体类型注册成功并构造 `App` 后发布 `app.created`。
- `RegisterUnit` 在底层 compute unit 注册成功后发布 `compute_unit.registered`。
- 图注册和内联单元定义注册全部成功、且已记录加载路径后发布 `graph.loaded`。

事件只描述已成功提交的状态；失败路径不发布成功事件。观察器仅用于诊断，调用 hook 时必须恢复并忽略
其 panic，避免观测代码破坏 App 的业务行为。

### 保持日志格式面向人类、事件字段面向程序

`WithDebugLogger` 将事件输出为现有中文格式，并为图加载补充实际解析出的文件路径。事件字段本身
不承诺依赖 logger 文本格式，降低后续调整文本的兼容性风险。

### 示例只负责启用观测

`example/daghttp` 在 `AssemblyConfig.Options` 中添加 `WithDebugLogger(logger)`，删除所有手写
“App 已创建 / 单元已注册 / 图已加载”日志及用于日志的第二次 `dagUnits()` 调用。

## Risks / Trade-offs

- [同步 hook 增加装配延迟] → hook 仅在低频装配节点调用；耗时观测由调用方异步化。
- [恢复 hook panic 可能隐藏观察器缺陷] → 仅限定在可选诊断 hook，文档明确其 panic 会被忽略；
  测试验证业务装配继续完成。
- [日志文本无法满足所有后端] → 保留结构化 `LifecycleHook` 供调用方直接桥接。

## Migration Plan

1. 添加可选 API 与事件发布，默认配置不输出日志。
2. 将 `daghttp` 示例切换至 `WithDebugLogger`。
3. 增加事件顺序、日志内容、默认静默及 hook panic 隔离测试。

该变更仅新增可选 API，无数据迁移或部署顺序要求。出现问题时移除 `WithDebugLogger` /
`WithLifecycleHook` 配置即可回到无日志行为。

## Open Questions

无。
