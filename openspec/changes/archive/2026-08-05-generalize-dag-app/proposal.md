## Why

当前 `StringApp` 将实体类型注册、生命周期管理和函数式计算单元这类通用应用装配能力，绑定到了
`string`/`google.protobuf.StringValue`。`Runtime` 已支持任意 protobuf payload，但其它 payload
仍需退回底层 API 手工完成同样的装配，形成不对称且难以扩展的接口。

仓库尚未形成外部使用方，适合现在以泛型 App 和显式编解码器替换该特例化门面，避免继续增加
`MessageApp`、`OrderApp` 等平行抽象。

## What Changes

- **BREAKING** 以 `App[T]` 替换 `StringApp`，由 `Codec[T]` 定义 payload 的 type URL、编码和解码。
- **BREAKING** 以泛型 `Unit[T]`、`Result[T]` 和 `App[T].Invoke` 替换 string 专属的 unit、call 与调用结果 API。
- 提供内置 `StringCodec`，使 `App[string]` 继续以 `google.protobuf.StringValue` 作为 payload。
- **BREAKING** 删除 `Runtime` 上仅服务 string 的实体类型、unit 注册与调用便捷 API；通用低层 `Runtime` 保持可用于异构、异步和复杂生命周期场景。
- 将 `example/daghttp` 与 `lab/app/dagsignal` 迁移为 `App[string]`，保持同步 HTTP echo 及异步 signal 示例的现有行为。
- 将实体类型与 schema 相关 Option 改为 payload 无关的命名。

## Capabilities

### New Capabilities

- `typed-dag-app`: 基于泛型 payload 和显式 codec 的 DAG 应用门面、单元注册与同步调用契约。

### Modified Capabilities

- `dag-invocation`: 以泛型化应用门面替换现有 `StringApp` 类型化运行时门面要求。
- `rpc-dag-bridge`: bridge 的 string HTTP 响应映射改为接收泛型 App 的 `Result[string]`。
- `isolated-daghttp-example`: 示例改为直接组合 `App[string]` 与 `StringCodec`。
- `uniface-lab`: dagsignal 的运行时装配改为使用泛型 App。

## Impact

受影响代码包括 `pkg/dag/invocation/app` 的公开 API、其单元测试、`example/daghttp`、`lab/app/dagsignal`
以及依赖 `StringCallResult` 的 DAG HTTP bridge。无需新增外部依赖；调用方需迁移到 `App[T]` 和 codec。

## Non-goals

- 不将 `App[T]` 扩展为多 payload 类型之间的图转换框架。
- 不隐藏或替代 `Runtime`、`dag.Engine` 的异构、异步 Signal/Saga 等底层生命周期 API。
- 不改变 graph loader、memory engine、DAG 执行语义或 HTTP 终态状态码映射。
