# isolated-daghttp-example Specification

## Purpose
TBD - created by archiving change add-isolated-daghttp-example. Update Purpose after archive.
## Requirements
### Requirement: 隔离的 DAG HTTP 功能样板间

系统 SHALL 在根模块提供 `example/daghttp` 目录，作为同步 DAG HTTP 编排的可运行功能样板间。该目录 SHALL 包含命令入口、echo 图 fixture、业务 compute unit、路由处理、测试和使用说明；从仓库根目录执行 `go run ./example/daghttp` SHALL 启动默认监听地址的服务。

#### Scenario: echo 请求经 DAG 返回终态 payload

- **WHEN** 服务运行且客户端向 `POST /echo` 提交请求体 `hello`
- **THEN** 服务 SHALL 为该请求创建独立的 DAG 实例并排空 echo 图
- **AND** 服务 SHALL 返回 HTTP 200 与图的终态 payload `echo:hello, hello`

#### Scenario: 示例可独立构建和测试

- **WHEN** 在仓库根目录执行 `go build ./example/daghttp` 与 `go test ./example/daghttp`
- **THEN** 两个命令 SHALL 成功
- **AND** 不要求构建或启动 `lab/` 子模块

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

### Requirement: 示例目录相互隔离

每个 `example/{功能}` 目录 SHALL 自己持有该功能所需的业务代码、fixture、测试和运行说明。`example/daghttp` SHALL NOT 引入跨示例共享的业务包、配置文件、fixture 目录或运行时状态；其运行时 SHALL 不使用包级全局状态。

#### Scenario: DAG HTTP 示例不共享示例资产

- **WHEN** 查看 `example/daghttp` 使用的 graph、compute unit 和运行配置
- **THEN** 这些资产 SHALL 位于 `example/daghttp` 或直接来自 `pkg/` 公共能力
- **AND** 它们 SHALL NOT 位于其他 `example/` 目录或共享示例辅助目录

