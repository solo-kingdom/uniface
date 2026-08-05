## 1. 建立独立样板间

- [x] 1.1 创建 `example/daghttp` 的可执行入口、README 与本地 echo 图 fixture，确定默认监听地址和 `-graph-dir` 参数。
- [x] 1.2 在示例入口直接创建 `app.StringApp`，注册 `daghttp.hello`/`daghttp.echo` 单元并加载自身 echo 图；确保退出时关闭 Runtime。
- [x] 1.3 使用 `rpc/server/http` 注册 `POST /echo`，为每个请求生成独立实体 ID，直接调用 `InvokeString` 并经 `dagbridge.ResponseForTerminalResult` 返回响应。

## 2. 验证示例边界与行为

- [x] 2.1 为 compute unit、图装配和 `/echo` 成功路径补充单元测试，验证 `hello` 输入返回 `echo:hello, hello`。
- [x] 2.2 增加示例不读取 Lab 配置、不导入 `lab/` 包且不维护包级运行时状态的静态边界检查或等效测试。
- [x] 2.3 在 README 记录从根目录构建、测试、启动和 curl 验证命令，并说明该示例直接使用公共 API、与其他 example 隔离。

## 3. 迁移并清理 Lab 接入

- [x] 3.1 删除 `lab/app/daghttp`、`lab/cmd/lab-dag-http` 及其专属 fixture 和测试。
- [x] 3.2 从 Lab Makefile、配置、compose、README 和域注册中删除 `daghttp` 二进制、端口、按域目标和 `LAB_MODULES` 集成，同时保留 `dag` 与 `dagsignal` 行为。
- [x] 3.3 更新受影响的 Lab 测试、文档断言和构建清单，移除已废弃的 DAG HTTP 验证 CLI 预期。

## 4. 完整验证

- [x] 4.1 执行 `go build ./example/daghttp`、`go test ./example/daghttp` 及根模块受影响包测试。
- [x] 4.2 在 `lab/` 模块执行受影响测试和 `go build ./...`，确认移除 `daghttp` 后其余 Lab 域仍可构建。
- [x] 4.3 运行示例服务并用 `curl -X POST` 对 `/echo` 做 smoke 测试，确认返回 200 与终态 payload。
