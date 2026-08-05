## MODIFIED Requirements

### Requirement: 示例直接使用公共 DAG 与 RPC 能力

`example/daghttp` SHALL 直接组合 `pkg/dag/invocation/app.App[string]`、`app.StringCodec`、公共 DAG
graph loader、`pkg/dag/invocation/httpapp`、`pkg/rpc/server`、`pkg/rpc/server/http` 和
`pkg/rpc/server/dagbridge`。示例 SHALL 注册自身的 `daghttp.hello` 与 `daghttp.echo`
`Unit[string]`，并从自身目录的 fixture 加载 graph。

示例 SHALL 使用 `DAGHTTPApp` 协调已装配 DAG App 与 RPC Server 的路由委托、启动和关闭；命令入口
SHALL 保留参数解析、日志和进程信号处理。示例 SHALL NOT 定义用于重新包装这些公共能力的
`Runtime`、`Service`、`Config` 类型，或 `Serve`、`LoadConfig` 函数；示例 SHALL NOT 依赖 `lab/`
中的源码、配置、fixture 或包。

#### Scenario: 同步终态通过公共 bridge 映射

- **WHEN** `/echo` 调用完成且 DAG 结果为 `COMPLETED`
- **THEN** 路由处理器 SHALL 使用 `dagbridge.ResponseForTerminalResult` 映射 `Result[string]`
- **AND** 响应 SHALL 为 HTTP 200 和终态值

#### Scenario: 示例不依赖 Lab

- **WHEN** 检查 `example/daghttp` 的 Go 源码和模块依赖
- **THEN** 示例 SHALL NOT 导入 `github.com/solo-kingdom/uniface/lab/...`
- **AND** 示例运行 SHALL NOT 读取 `LAB_*` 环境变量或 Lab 配置文件
