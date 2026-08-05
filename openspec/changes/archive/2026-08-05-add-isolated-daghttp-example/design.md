## Context

`lab/app/daghttp` 当前提供同步的 `POST /echo` DAG HTTP 演示，但其运行依赖 Lab 子模块的配置文件、环境变量、状态记录、生命周期命令和 `Service`/`Serve`/`LoadConfig` 等应用封装。它适合验证台，却不能清晰呈现业务进程如何直接组合根模块的 DAG 与 RPC 能力。

本次建立 `example/daghttp` 作为首个 `example/{功能}` 目录。每个示例是可独立理解、构建、测试和运行的功能样板间；示例间没有源码、配置、fixture 或运行时共享依赖。

## Goals / Non-Goals

**Goals:**

- 以最小可运行的 HTTP echo 场景展示 `StringApp`、函数式 compute unit、YAML graph、统一 RPC Server 和 DAG 终态 HTTP 映射的完整组合。
- 让示例代码直接调用公共包 API，避免定义仅为隐藏装配流程的配置、运行时或服务包装层。
- 将图、unit、路由、命令入口、测试和说明都保存在 `example/daghttp`，并移除对应 Lab 功能及其构建/启动入口。

**Non-Goals:**

- 不建立示例共享框架、共享 `internal` 包或跨示例注册表。
- 不迁移 `dagsignal` 或其他 Lab 域。
- 不变更公共 DAG/RPC API，不提供持久化 store、配置文件或环境变量覆盖。

## Decisions

### 目录以 `example/daghttp` 为唯一边界

在根模块创建 `example/daghttp`，包含可执行包、图 fixture、单元测试与 README。命令从仓库根目录以 `go run ./example/daghttp` 运行；图目录可由命令行参数覆盖，以保持示例可从不同工作目录调用。

备选方案是在 `lab/app/daghttp` 保留实现并新增文档链接。该方案仍要求读者理解 Lab 的配置和生命周期封装，且会产生两种示例入口，因此不采用。

### 直接组合公共 API，不创建示例应用门面

命令入口直接完成以下步骤：创建 `app.StringApp`、注册 `daghttp.hello`/`daghttp.echo` 函数式单元、从同目录图文件加载 `echo`、创建 `rpc/server/http` 服务并注册 `/echo` 路由。路由处理器直接调用 `StringApp.InvokeString`，并使用 `dagbridge.ResponseForTerminalResult` 完成终态映射。

示例可保留为测试和可读性服务的无状态私有函数（例如单元函数或路由注册函数），但不得定义替代底层 API 的 `Runtime`、`Service`、`Config`、`Serve` 或 `LoadConfig` 类型/函数。保留现有 Lab 封装作为迁移目标会掩盖公共 API 调用链，故不采用。

### 每次请求使用独立 ID 并完整释放 Runtime

示例通过 `StringApp.NewEntityIDGen("http")` 为每次 `/echo` 请求生成实体 ID；主函数在服务退出后关闭 `StringApp`。这复用既有线程安全 ID 生成和资源生命周期契约，而不维护示例级全局状态。

### 从 Lab 完整移除 DAG HTTP 域

删除 `lab/app/daghttp`、`lab/cmd/lab-dag-http` 及其测试/fixture，并从 Lab Makefile、README、配置、compose 和域清单中移除 `daghttp`。`dagsignal` 继续保留；其不依赖 DAG HTTP 实现。

替代方案是同时保留 Lab 版本和 example 版本。这会使同一示例存在两套实现并持续漂移，不符合迁移目标。

## Risks / Trade-offs

- [示例没有 Lab 配置层，运行目录错误时图文件可能无法找到] → 提供默认相对路径、`-graph-dir` 参数和 README 中的仓库根目录运行命令。
- [迁移删除 Makefile 域可能误伤 `dagsignal` 的既有组合启动] → 修改前以引用搜索确认 DAG HTTP 专属项，只删除 `daghttp` 条目，并执行 Lab 测试和目标构建。
- [示例的极简结构可能不覆盖生产运维需求] → README 明确其为 API 组合样板，而非生产服务模板；监控、配置与持久化保持在范围外。

## Migration Plan

1. 新增并测试 `example/daghttp`，确认在根模块中可独立运行且 `/echo` 返回 DAG 终态 payload。
2. 从 Lab 构建、启动、文档和配置中移除 DAG HTTP 域，并删除其专属源码。
3. 执行根模块与 Lab 受影响测试、示例构建和 README 中的 smoke 命令。
4. 如需回滚，恢复删除的 Lab 文件和 `daghttp` 域注册；新增 example 不影响公共 API 或其他 Lab 域。

## Open Questions

无。首个样板间固定使用同步 echo 场景；后续功能示例按同一隔离原则单独设计。
