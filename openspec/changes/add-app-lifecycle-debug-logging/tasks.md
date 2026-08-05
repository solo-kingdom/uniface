## 1. 生命周期观测 API

- [x] 1.1 在 `pkg/dag/invocation/app` 定义 `LifecycleEvent`、`LifecycleHook` 与安全发布辅助逻辑。
- [x] 1.2 增加 `WithLifecycleHook` 与 `WithDebugLogger` Option；实现按配置顺序调用及中文日志格式。

## 2. App 生命周期集成

- [x] 2.1 在 `NewApp` 实体类型注册成功后发布包含实体类型和 schema 版本的 `app.created` 事件。
- [x] 2.2 在 `RegisterUnit` 成功后发布包含单元 ID 的 `compute_unit.registered` 事件。
- [x] 2.3 在图及内联单元定义注册、加载路径记录成功后发布包含图 ID 和路径的 `graph.loaded` 事件。

## 3. 示例与验证

- [x] 3.1 更新 `example/daghttp`，启用 `WithDebugLogger` 并删除重复的手写装配日志。
- [x] 3.2 为默认静默、事件字段与顺序、失败不发布成功事件、hook panic 隔离和调试日志新增单元测试。
- [x] 3.3 运行 `gofmt` 与相关 DAG App 测试，确认既有装配和调用行为不变。
