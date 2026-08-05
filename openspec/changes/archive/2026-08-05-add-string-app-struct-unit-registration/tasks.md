## 1. StringApp 注册 API

- [x] 1.1 定义公开的 `StringUnit` 结构体，包含单元 ID 和 `StringFunc`。
- [x] 1.2 将 `StringApp.RegisterUnit` 迁移为接收 `StringUnit`，并保留注册失败后关闭 Runtime 的语义。
- [x] 1.3 实现 `StringApp.RegisterUnits([]StringUnit)`，按输入顺序注册、首次失败即停止并关闭 Runtime，且不回滚已成功注册的单元。

## 2. 调用方与测试

- [x] 2.1 迁移仓库内 `StringApp.RegisterUnit` 的示例和调用点，并在适合的启动装配点使用列表注册。
- [x] 2.2 更新单项注册测试，覆盖结构化参数和注册失败关闭 Runtime。
- [x] 2.3 新增批量注册成功及中途失败的测试，验证顺序、停止后续注册和 Runtime 已关闭。

## 3. 验证

- [x] 3.1 运行 `gofmt` 并执行 `go test ./pkg/dag/invocation/app/...`。
- [x] 3.2 执行受影响示例的测试或构建，确认 API 迁移完成。
