## 1. 应用装配接口

- [x] 1.1 在 `pkg/dag/invocation/app` 定义泛型装配配置与构造入口，组合 codec、App 选项、Unit 列表和待加载 graph ID。
- [x] 1.2 实现装配顺序、阶段化错误上下文与失败关闭，复用既有 `NewApp`、`RegisterUnits`、`LoadGraphID` 语义。
- [x] 1.3 为成功装配、单元注册失败和图加载失败补充单元测试，验证资源关闭行为。

## 2. 同步 DAG HTTP bridge

- [x] 2.1 在 `pkg/rpc/server/dagbridge` 定义泛型 handler 策略及构造 API，覆盖请求解码、entity ID、终态映射和错误映射。
- [x] 2.2 实现基于单次 `App[T].Invoke` 的 handler，确保不直接操作底层 Engine、不注册路由且无包级可变状态。
- [x] 2.3 实现 string 请求体便利 handler：完成态返回 string body，默认失败响应不暴露 payload 或内部错误，并支持策略覆盖。
- [x] 2.4 为泛型与 string handler 补充测试：完成态、解码错误、Invoke 错误、非完成态、唯一 entity ID 与映射覆盖。

## 3. 示例与验证

- [x] 3.1 使用应用装配器和 string bridge handler 精简 `example/daghttp` 的 DAG 装配及 `/echo` 路由代码，同时保留业务 unit、图、日志和进程生命周期。
- [x] 3.2 更新示例测试与 README，说明同步适配边界、可替换的错误策略及生产接入责任。
- [x] 3.3 执行 `gofmt`、相关包测试、`go build ./example/daghttp` 与 `go test ./example/daghttp`，修复发现的问题。
