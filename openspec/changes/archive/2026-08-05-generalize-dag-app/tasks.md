## 1. 泛型 App 基础

- [x] 1.1 在 `pkg/dag/invocation/app` 定义 `Codec[T]`、`StringCodec`、`Unit[T]` 与 `Result[T]`，并覆盖 StringValue 的 type URL、编码、解码和错误路径测试。
- [x] 1.2 实现 `App[T]`、`NewApp[T]` 与中立的实体类型/schema Option；注册 codec 的实体类型并保留 Runtime 嵌入与构造失败关闭语义。
- [x] 1.3 实现 `App[T].RegisterUnit`、`RegisterUnits` 和 `Invoke`，以 codec 适配 `dag.ComputeUnit` 与同步调用，并测试完成、失败、WAITING、注册首错停止和自动关闭。
- [x] 1.4 删除 `StringApp`、`StringUnit`、`StringFunc`、`StringCall`、`StringCallResult`、`NewStringApp`、`WithString*` 及 Runtime 的 string 专属注册/调用 API；删除或迁移仅为这些 API 服务的 string helper 与测试。

## 2. 依赖方迁移

- [x] 2.1 将 `pkg/rpc/server/dagbridge` 和测试迁移为接收 `*app.Result[string]`，保持既有五种状态和 nil 的 HTTP 响应映射。
- [x] 2.2 将 `example/daghttp` 迁移为构造 `App[string]`、注册 `Unit[string]`、调用 `Invoke`，并更新源码注释、README 与测试。
- [x] 2.3 将 `lab/app/dagsignal` 及测试迁移为 `App[string]` 装配；保持经嵌入 Runtime 的 Engine 执行 Start、Signal、Drain 的异步路径。

## 3. 验证与文档

- [x] 3.1 更新 `pkg/dag/invocation/app` 包文档，说明 App 的同质同步边界以及异构、Signal/Saga 应使用 Runtime/Engine。
- [x] 3.2 全仓搜索并清除已删除的 `StringApp`、`InvokeString`、`RegisterString*`、`StringCall*` 和旧 Option 引用。
- [x] 3.3 执行 `go test ./...`、`go build ./example/daghttp`、`go test ./example/daghttp`，并在 `lab/` 子模块执行相关 dagsignal 测试与构建。
