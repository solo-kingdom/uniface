## Context

`app.Runtime` 是面向底层 DAG runtime 的类型无关装配层，但其上层仅有 `StringApp`：
它固定注册 `google.protobuf.StringValue`，并提供 string 专属的 unit、调用和结果类型。
这使相同的「注册一个实体类型、绑定 TypeKey、注册同质 compute unit、同步执行」模式无法复用于
其它 payload。`example/daghttp` 和 `lab/app/dagsignal` 是当前仅有的调用方，尚无兼容包袱。

约束：

- 根模块保持零新增外部依赖，继续使用 protobuf `Any` 作为 DAG payload。
- `App[T]` 只服务单一同质 payload 的同步调用与函数式 compute unit；底层 Runtime 继续承担异构和异步流程。
- HTTP bridge 的响应体仍是字节序列，不能无约束地从任意 `T` 推导编码。

## Goals / Non-Goals

**Goals:**

- 用一个泛型、codec 驱动的 `App[T]` 替换 string 专属应用门面。
- 让类型 URL、`T` 与 `Any` 的转换由显式 `Codec[T]` 负责，并内置 string 实现。
- 保留既有注册失败即关闭 Runtime、批量注册首错停止、图加载和异步底层 API 的语义。
- 将 daghttp 与 dagsignal 迁移至 `App[string]`，不改变运行行为。

**Non-Goals:**

- 不用 `App[T]` 建模输入/输出类型不同的 node、跨实体 graph 或异步 Signal/Saga。
- 不对任意 `T` 自动定义 HTTP 序列化；HTTP bridge 继续是 string 同步响应的桥接器。
- 不保留 `StringApp` 或其它 string 专属公开 API 的兼容层。

## Decisions

### D1：以 `App[T]` 和显式 `Codec[T]` 表达 payload 边界

`Codec[T]` 提供 payload type URL、将输入编码为 `*anypb.Any`、以及从终态 snapshot 解码为 `T` 的能力。
`NewApp[T](codec Codec[T], opts ...Option)` 使用 codec 的 type URL 注册实体类型并保存 TypeKey。

泛型参数不约束为 `proto.Message`。string 不是 protobuf message，且 `StringCodec` 必须继续使用
`wrapperspb.StringValue` 完成 wire 编码。proto 业务对象由调用方提供相应的 codec。

替代方案：

- `App[T proto.Message]`：拒绝，会重新排除 scalar 和自定义值类型。
- 在 App 内以类型断言自动选择 protobuf codec：拒绝，隐式规则无法表达 type URL、零值解码和自定义编码。
- 分别增加 `MessageApp`、`OrderApp`：拒绝，会复制 StringApp 的生命周期与注册规则。

### D2：函数式单元和同步结果保持同质

`Unit[T]` 含 `ID` 与 `Func func(context.Context, T) (T, error)`；App 将它适配成
`dag.ComputeUnit`，以 codec 解码输入 snapshot 并编码输出 mutation。`Result[T]` 组合既有
`CallResult` 并仅在 COMPLETED 时填充 `Value T`。

这与现有 StringApp 的行为等价，且刻意不覆盖类型转换 node。需要不同 input/output 类型、直接传
`Any` 或更复杂生命周期的调用方继续使用 `Runtime`。

### D3：统一公开 API，直接删除 string 专属层

公开入口收敛为 `NewApp`、`App[T].RegisterUnit`、`RegisterUnits` 和 `Invoke`；选项使用中立的
`WithEntityType`、`WithSchemaVersion`。删除 `StringApp`、`StringUnit`、`StringFunc`、
`StringCall`、`StringCallResult`、`NewStringApp`、`WithString*` 以及 Runtime 的
`RegisterString*` / `InvokeString`。

`StringCodec` 是包内置 codec，不再保留 `MarshalString` / `UnmarshalString` 这类仅为 App
适配服务的公开快捷路径。

### D4：HTTP bridge 显式保持 string 输出边界

`dagbridge.ResponseForTerminalResult` 改接收 `*app.Result[string]`，保留当前 200/500 状态映射
和字节响应体格式。它不尝试泛型化 HTTP body：任意 `T` 的 JSON、protobuf 或二进制编码属于传输
或业务边界，应由未来独立 API 明确设计。

### D5：示例使用 `App[string]`，异步示例只使用其装配能力

`example/daghttp` 使用 `NewApp(app.StringCodec{}, ...)` 注册 `Unit[string]` 并调用 `Invoke`。
`lab/app/dagsignal` 使用同一 App 注册实体类型和加载图，但仍通过嵌入 Runtime 的 Engine API 完成
Start、Signal 和 Drain；它不调用同步 `Invoke`。

## Risks / Trade-offs

- [Codec 实现错误导致类型 URL 与 payload 不一致] → 构造、注册、调用和错误解码测试覆盖 codec 边界。
- [App 被误用于异构 graph] → 文档和类型签名限制为 `T → T`；保留 Runtime 作为明确的低层出口。
- [删除 API 造成仓库遗漏] → 以全仓搜索、根模块测试、lab 子模块测试和 example 独立构建验证迁移。
- [泛型 Result 不适合直接形成 HTTP body] → bridge 固定 `Result[string]`，不定义隐式序列化。

## Migration Plan

1. 实现 codec、泛型 App/unit/result，并将 string 编解码迁入 `StringCodec`。
2. 迁移 dagbridge、daghttp、dagsignal 及测试到 `App[string]`。
3. 删除 StringApp 与 Runtime 的 string 专属 API，执行全仓引用检查。
4. 运行根模块、example 和 lab 的测试与构建。

本变更在尚无外部使用方时完成；若实施中发现下游依赖，暂停删除并另行评估兼容策略。回滚时整体
revert 本变更即可恢复原 API。

## Open Questions

- 无。protobuf 业务对象的 codec 由首次真实调用方定义，而非在本变更预设通用构造器。
