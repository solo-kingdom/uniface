## 1. DAGHTTPApp 编排器

- [x] 1.1 新建 `pkg/dag/invocation/httpapp`，实现 `DAGHTTPApp[T]`、非空依赖校验和路由、运行、优雅停止委托。
- [x] 1.2 实现并发安全且幂等的 `Close`：先关闭 Server、再关闭 DAG App，并使用 `errors.Join` 保留两个关闭错误。
- [x] 1.3 为构造校验、路由和启动委托、关闭顺序、关闭错误及重复关闭补充单元测试。

## 2. bridge 路由注册

- [x] 2.1 在 `pkg/rpc/server/dagbridge` 实现泛型 `Register`，复用 `NewHandler` 后委托 `rpcserver.Server.Handle`。
- [x] 2.2 实现 string 便利注册 API，复用 `NewStringHandler` 且不引入具体 HTTP 传输依赖。
- [x] 2.3 为成功注册与无效 handler 配置不注册路由补充测试。

## 3. 示例迁移与验证

- [x] 3.1 重构 `example/daghttp`：删除无行为增量的 Server 包装，使用 `DAGHTTPApp` 协调资源生命周期，并通过 bridge 注册 `/echo`。
- [x] 3.2 更新示例测试，覆盖公共编排器下的 echo 路由与资源关闭语义。
- [x] 3.3 运行 `gofmt`、相关包测试、`go build ./example/daghttp`、`go test ./example/daghttp` 及根模块测试。
