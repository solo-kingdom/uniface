# Uniface Lab

uniface 能力验证台——独立 lab 子模块，通过 CLI 与 Web Dashboard 验证 KV、Config、Load Balancer、Queue、DAG 五类能力，并以 `lab-dag-signal` 演示异步 WAIT+signal HTTP 编排。

## 快速开始

```bash
# 从仓库根目录 — 全量启动（与变更前行为一致）
make lab-build
make lab-up      # 启动 docker-compose + 六进程
make lab-down    # 停止
```

Dashboard: http://localhost:3000

### 按域验证

仅验证单一能力域时，无需启动全部中间件与进程：

```bash
# 仅 DAG（无 compose 依赖，最快）
make lab-up-dag
curl http://localhost:8085/api/status   # 或 CLI: lab/bin/lab-dag graph load --graph echo
make lab-down-dag

# 仅 DAG Signal 服务（前台运行；POST /start 停在 WAITING，POST /signal/{id} 推进）
make lab-up-dag-signal
curl -X POST http://localhost:8087/start -d 'hello'  # → 202 + {"entity_id","status":"WAITING"}

# 多域组合
make lab-up LAB_MODULES=kv,dag
make lab-up LAB_MODULES=dag,dagsignal  # 同时启两个 DAG 域，不启 compose
make lab-down LAB_MODULES=dag       # 仅停 dag，不影响 kv
```

域与 compose profile 对应：`kv` → redis、`config` → consul、`queue` → nats；`lb` / `dag` / `ui` 无外部中间件。单域 `make lab-up-<域>` **前台阻塞**（Ctrl+C 停止）；聚合 `make lab-up` 仍后台启动，可用 `make lab-down` / `lab-down-<域>` 停止。

## 配置

默认配置：`configs/default.yaml`

环境变量覆盖（重启对应 CLI 后生效）：

| 变量 | 说明 |
|------|------|
| `LAB_KV_IMPL` | `redis` / `boltdb` |
| `LAB_CONFIG_IMPL` | `consul` |
| `LAB_LB_IMPL` | `roundrobin` / `random` / `weighted` / `consistenthash` |
| `LAB_QUEUE_IMPL` | `nats` / `kafka` / `rabbitmq` / `natsjetstream` |
| `LAB_CONFIG` | 配置文件路径 |

## CLI 工具

| 工具 | 端口 | 子命令 |
|------|------|--------|
| `lab-kv` | 8081 | `set`, `get`, `delete`, `list`, `exists`, `run-conformance`, `serve` |
| `lab-config` | 8082 | `put`, `get`, `delete`, `watch`, `serve` |
| `lab-lb` | 8083 | `add`, `remove`, `select`, `simulate`, `switch`, `serve` |
| `lab-queue` | 8084 | `publish`, `subscribe`, `bench`, `serve` |
| `lab-dag` | 8085 | `graph load`, `start`, `status`, `signal`, `journal`, `run-once`, `serve` |
| `lab-dag-signal` | 8087 | `serve`（`-addr` 覆盖地址） |
| `lab-ui` | 3000 | Dashboard 聚合 |

示例：

```bash
cd lab
LAB_KV_IMPL=boltdb ./bin/lab-kv set --key foo --value bar
LAB_KV_IMPL=boltdb ./bin/lab-kv get --key foo

./bin/lab-dag graph load --graph echo
./bin/lab-dag start --graph echo --entity-id inst-001
```

### 声明式 HttpUnit

DAG 支持**配置驱动**的 HTTP 计算单元——业务方无需为每个节点写 Go 代码，YAML 内联 `unit.http` 即可调用远程服务。fixture `http_call.yaml` 演示黄金路径：

```yaml
nodes:
  call:
    kind: compute
    unit:
      http:
        url: http://127.0.0.1:18099   # service 走 Balancer 解析；url 直连兜底
        path: /echo
        method: POST
        retry_on:
          retry_status_codes: [502, 503, 504]
          fail_status_codes: [400, 404]
        response:
          mode: auto                  # 默认：2xx → update；mode: mutation 直接 apply EntityMutation
          payload_field: Order        # 可选：从 response 投影子字段
    retry_policy:
      max_attempts: 3
    transitions:
      - target: done
```

内置 mock HTTP 服务（`serve` 自动启动，或 `start --mock-http 127.0.0.1:18099` 显式启动）回写处理后的 payload，演示 2xx → update 全流程：

```bash
./bin/lab-dag start --graph http_call --entity-id h1 --payload hello --mock-http 127.0.0.1:18099
# status=INSTANCE_STATUS_COMPLETED node=done
```

**Balancer 集成**：`http.service` 通过 `pkg/dag/units/balanceradapter` 包装 `Balancer[http.Client]` 解析实例（注入 `dag.WithHTTPResolver`）。lab wiring 默认注入 nil resolver（仅支持 `url` 直连）；业务进程可注入真实 Balancer 启用 `service` 路由。

### DAG Signal HTTP 服务（lab-dag-signal）

`lab-dag-signal` 演示「HTTP 请求 → 实例停在 WAITING → 另一端点 signal 推进到终态」的
异步编排范式：通过 `pkg/rpc/server` 的 `NewHTTPServer` 启动（非直接手写 `net/http`），
对外暴露 `POST /start`、`POST /signal/{entityID}`、`GET /instances/{entityID}`。
approval 图入口即 `wait` 节点，故 `POST /start` 后实例立刻停在 `WAITING`，由
`POST /signal/{entityID}` 投递 `approval` 信号推进到 `success` 终态：

```bash
make lab-up-dag-signal   # 前台运行，Ctrl+C 停止
# 1. 启动实例（停在 WAITING）→ 返回 202 + entity_id
eid=$(curl -s -X POST http://localhost:8087/start -d 'hello' | sed 's/.*"entity_id":"\([^"]*\)".*/\1/')
# 2. 投递 approval 信号推进到 COMPLETED → 返回 200
curl -X POST http://localhost:8087/signal/$eid                    # → {"status":"INSTANCE_STATUS_COMPLETED"} (200)
# signal 名不匹配 → 400
curl -X POST "http://localhost:8087/signal/$eid?signal=unknown"   # → 400
# 3. 查询实例状态
curl http://localhost:8087/instances/$eid                          # → 状态 JSON
curl http://localhost:8087/api/status                              # → 域状态
```

异步映射：`WAITING` → 202、`COMPLETED` → 200、`FAILED`/`COMPENSATED`/`CANCELLED` → 500。
`dagsignal` **不调** `App[string].Invoke`（同步入口），而是经
`sa.Memory().Engine()` 走底层 `StartInstance` / `DeliverSignal` /
`DrainInstance` / `GetInstance`（参见 `pkg/dag/invocation/app/doc.go`）。终态映射由
本包私有纯函数自治（不复用 `dagbridge.ResponseForTerminalResult`，其同步语义把
`WAITING` 映射为 500，与异步应用冲突）。`dagsignal` 域与 `dag` 完全隔离：
自带 `fixtures/graphs/approval.yaml`，不注册任何 COMPUTE unit（演示焦点为 WAIT + signal 路由）。

同步 DAG HTTP 编排样板见根模块的 [`example/daghttp`](../example/daghttp/)；`dagsignal`
演示异步编排（请求 = 启动，后续请求 = signal 推进）。

## Docker Compose Profiles

```bash
docker compose --profile kv up -d redis
docker compose --profile config up -d consul
docker compose --profile queue up -d nats
docker compose --profile all up -d
```

可选 profiles：`kv`, `config`, `queue`, `queue-kafka`, `queue-rabbit`, `kv-aerospike`, `all`

> **注意**: Aerospike KV 适配器在当前 `pkg` 中未完整实现 `kv.Storage` 接口，lab wiring 暂不支持 `LAB_KV_IMPL=aerospike`，compose 仍提供 aerospike 服务供后续接入。

## 架构

```
lab/
├── cmd/           # CLI 入口（含 lab-dag-signal 异步编排）
├── internal/
│   ├── wiring/    # 工厂层（yaml + 环境变量）
│   ├── web/       # 共享 HTTP + htmx UI
│   ├── kv/ config/ lb/ queue/ dag/（含 fixtures）
│   ├── conformance/
│   └── fixtures/graphs/
├── app/           # 自包含 DAG HTTP 应用（dagsignal/ 异步，含 fixtures）
├── scripts/       # 运维脚本（launch.sh：后台启动 + 记录 PID）
└── configs/default.yaml
```

## 构建

lab 为独立子模块，不参与根模块 `make test` 与 `scripts/tag.sh` 版本发布。

```bash
cd lab && make build
```
