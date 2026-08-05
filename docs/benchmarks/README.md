# 性能基准

本目录记录 Uniface 各路径在统一场景下的对照基准。所有数字均为多次运行的均值，会随硬件、Go 版本与运行时配置漂移；这里用于方向性对比，不作为绝对结论。

## 入口

- [`daghttp-vs-daghttpbase.md`](./daghttp-vs-daghttpbase.md) — 同步 DAG HTTP 端点（`example/daghttp`）与非 DAG 直接 handler 端点（`example/daghttpbase`）的端到端对照基准，给出 10–40× 量级的差距数据。
- [`daghttp-profile-analysis.md`](./daghttp-profile-analysis.md) — 基于 `pprof` 的 CPU / 内存 / 业务阶段 profile 分析，定位 DAG 引擎路径下 ~32% CPU 来自 `LineStore.ListRunnableInstances` + `LineStore.ListWaitingTimeouts` 全表扫描等具体瓶颈，并给出优化方向与伪代码。

## 复现

```bash
# 从仓库根目录
# 端到端吞吐 / 延时对照
go test -bench=BenchmarkCompare -benchtime=3s -run=^$ -count=2 ./example/daghttpbase

# 业务阶段微基准（不打 HTTP）
go test -bench=BenchmarkMicro_ -benchtime=1s -run=^$ ./example/daghttpbase

# 收集 profile
go test -bench=BenchmarkCompare_HTTP -benchtime=3s -run=^$ \
    -cpuprofile=/tmp/cpu.prof -memprofile=/tmp/mem.prof ./example/daghttpbase

# 用 pprof 查看热点
go tool pprof -top -cum /tmp/cpu.prof
go tool pprof -top -alloc_space /tmp/mem.prof
```

具体子基准名与参数请参见各文档的「复现方式」一节。

## 优化分析

- [`daghttp-optimization.md`](./daghttp-optimization.md) — 承接 profile 分析，给出 5 类优化路径（按收益排序）：单实例快速路径 / 状态分桶 / 零拷贝 / journal 可选 / Caller-Provides-Ref，含代码伪代码、兼容性分析与预期收益估算。**仅分析与设计**，不含实现。