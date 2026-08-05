## MODIFIED Requirements

### Requirement: 终态到 HTTP 响应的统一映射

`dagbridge` SHALL 提供
`ResponseForTerminalResult(r *app.Result[string]) *rpcserver.Response`，按 `Result[string]` 的实例状态
返回统一的 `rpcserver.Response`：

- `IsCompleted() == true` → `StatusCode = 200`，`Body = r.Value`
- `IsWaiting() == true` → `StatusCode = 500`，`Body` 含 `"instance still WAITING"` 说明（同步调用不应当进入 WAITING）
- 其余终态（`FAILED` / `COMPENSATED` / `CANCELLED`） → `StatusCode = 500`，`Body` 形如 `"terminal <Status>: <Value>"`
- 入参 `r == nil` → `StatusCode = 500`，`Body` 含 `"nil dag result"` 说明

`dagbridge` SHALL NOT 改变 `Result[string]` 内容，不得 panic，不得发起新的 DAG 调用。

#### Scenario: COMPLETED 映射 200

- **WHEN** 调用 `ResponseForTerminalResult` 传入 `IsCompleted() == true` 的 `Result[string]`，其 `Value` 为 `"echo:hello"`
- **THEN** 返回 `Response{StatusCode: 200, Body: []byte("echo:hello")}`

#### Scenario: FAILED 映射 500 并附原因

- **WHEN** 调用 `ResponseForTerminalResult` 传入 `Status() == FAILED`、`Value` 为 `"boom"` 的 `Result[string]`
- **THEN** 返回 `Response{StatusCode: 500}`，且 `Body` 包含 `"FAILED"` 与 `"boom"`

#### Scenario: WAITING 在同步调用上下文映射 500

- **WHEN** 调用 `ResponseForTerminalResult` 传入 `IsWaiting() == true` 的 `Result[string]`
- **THEN** 返回 `Response{StatusCode: 500}`，且 `Body` 含 `"WAITING"`

#### Scenario: nil 入参

- **WHEN** 调用 `ResponseForTerminalResult(nil)`
- **THEN** 返回 `Response{StatusCode: 500}`，且 `Body` 含 `"nil dag result"`
- **AND** 不 panic
