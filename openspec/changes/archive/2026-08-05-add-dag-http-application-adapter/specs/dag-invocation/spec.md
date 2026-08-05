## ADDED Requirements

### Requirement: 声明式同步 DAG 应用装配

`pkg/dag/invocation/app` SHALL 提供泛型应用装配入口，接收 `Codec[T]`、现有 Runtime/App 配置、`[]Unit[T]` 和待加载的 graph ID，并按“创建 App、注册单元、加载图”的顺序构造可调用的 `App[T]`。

装配入口 SHALL 复用 `NewApp`、`RegisterUnits` 与 `LoadGraphID` 的既有语义；不得自动扫描目录、注册未声明的业务单元或引入包级运行时状态。

#### Scenario: 成功装配并同步调用

- **WHEN** 调用方提供有效的 string codec、图目录、实体类型、两个 Unit 和 graph ID `"echo"`
- **THEN** 装配入口 SHALL 返回已注册所给 Unit 且已加载 `"echo"` 图的 `App[string]`
- **AND** 调用方 SHALL 能够直接调用 `Invoke` 执行该图

#### Scenario: 装配失败释放运行时

- **WHEN** App 创建后，任一单元注册或图加载失败
- **THEN** 装配入口 SHALL 关闭已创建的 App Runtime
- **AND** SHALL 返回包含失败阶段上下文的 error
