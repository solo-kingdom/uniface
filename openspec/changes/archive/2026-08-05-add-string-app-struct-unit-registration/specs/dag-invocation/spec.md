## MODIFIED Requirements

### Requirement: StringApp 类型化运行时门面

`pkg/dag/invocation/app` SHALL 提供 `StringApp` 类型 —— 一个预注册 `google.protobuf.StringValue` 实体类型并封装 `EntityTypeKey` 的 `Runtime` 视图，**专门**服务于以 string 为唯一 payload 类型的"输入 payload、执行 graph、返回终态值"同步调用场景。

`StringApp` SHALL 暴露下列方法（不暴露 `TypeKey`，调用方无需关心）：

- `RegisterUnit(unit StringUnit) error` —— 注册结构化定义的函数式 string compute unit；`StringUnit.ID` 唯一；注册失败时 StringApp SHALL 自动 `Close` 底层 Runtime。
- `RegisterUnits(units []StringUnit) error` —— 按输入顺序注册一组函数式 string compute unit；任一项注册失败时 SHALL 停止后续注册并自动 `Close` 底层 Runtime，且不回滚此前成功注册的单元。
- `InvokeString(ctx context.Context, graphID, entityID, payload string) (*StringCallResult, error)` —— 类型化调用，隐藏 `TypeKey` 参数。
- `LoadGraphID(graphID string) (*dagv1.GraphSpec, error)` —— 透传底层 `Runtime.LoadGraphID`。
- `Close() error` —— 透传底层 `Runtime.Close`。
- `LoadedGraphs() map[string]string` —— 透传底层 `Runtime.LoadedGraphs`。

`StringUnit` SHALL 为公开结构体，至少包含 `ID string` 与 `Func StringFunc` 字段。

`NewStringApp(opts ...Option) (*StringApp, error)` SHALL 预注册 StringValue 实体类型（`entityType = "app.String"`，`schemaVersion = "v1"`，可被 Option 覆盖）；预注册失败时 SHALL 关闭底层 Runtime 并返回 error。

`StringApp` SHALL NOT 替换 `app.Runtime` 的既有 API —— 两者并存；调用方可继续直接使用 `app.Runtime` 获得完整能力。`StringApp` SHALL NOT 自动注册任何业务计算单元、graph 或 fixture。

#### Scenario: 构造与注册单元

- **WHEN** 调用 `NewStringApp()` 获得 `StringApp` 后，调用 `RegisterUnit(StringUnit{ID: "lab.hello", Func: helloFunc})`
- **THEN** `RegisterUnit` 返回 nil
- **AND** StringApp 内部 Runtime 已注册对应 `EntityTypeRegistration`（`type.googleapis.com/google.protobuf.StringValue`）与 `lab.hello` 的 `ComputeUnitDef`

#### Scenario: 注册失败自动关闭

- **WHEN** 调用 `RegisterUnit(StringUnit{...})` 因 `StringUnit.ID` 重复、底层 Engine 错误或注册校验失败返回 error
- **THEN** StringApp SHALL 在返回该 error 前 `Close` 底层 Runtime
- **AND** 后续 `InvokeString` / `Close` 调用 SHALL 返回"`runtime closed`"类错误而非 panic

#### Scenario: 批量注册单元

- **WHEN** 调用 `RegisterUnits([]StringUnit{{ID: "lab.hello", Func: helloFunc}, {ID: "lab.echo", Func: echoFunc}})`
- **THEN** `RegisterUnits` 返回 nil
- **AND** StringApp 内部 Runtime 已注册两条对应的 `ComputeUnitDef`

#### Scenario: 批量注册失败自动关闭

- **WHEN** `RegisterUnits` 中某项因重复 `StringUnit.ID` 或底层 Engine 错误返回 error
- **THEN** StringApp SHALL 在返回该 error 前停止后续注册并 `Close` 底层 Runtime
- **AND** 此前成功注册的单元不被回滚
- **AND** 后续 `InvokeString` / `Close` 调用 SHALL 返回"`runtime closed`"类错误而非 panic

#### Scenario: InvokeString 隐藏 TypeKey

- **WHEN** 调用 `InvokeString(ctx, "echo", "e1", "hello")` 加载了 graph_id="echo" 的图
- **THEN** 调用方不需要提供 `TypeKey`
- **AND** 内部自动以 StringApp 绑定的 `EntityTypeKey` 构造 `StringCall` 并委托 `Runtime.InvokeString`

#### Scenario: 与 app.Runtime 并存

- **WHEN** 业务方使用既有 `app.Runtime` 直接调用 `RegisterStringUnit` 或 `InvokeString` 传 `StringCall{TypeKey: ...}` 的代码
- **THEN** 行为与本次变更前保持一致
- **AND** StringApp 不影响 `app.Runtime` 的内部状态

#### Scenario: 不内置业务单元

- **WHEN** 调用 `NewStringApp()` 不调用任何 `RegisterUnit` 或 `RegisterUnits`
- **THEN** 返回的 StringApp 内部 Runtime 不包含 `lab.hello` / `lab.echo` / 任何 `lab.*` 命名空间下的单元
- **AND** 加载任何引用这些单元的 graph 会得到"`unit not registered`"错误
