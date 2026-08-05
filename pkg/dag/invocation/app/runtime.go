package app

import (
	"fmt"
	"log"
	"sync"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/loader"
	invocationmemory "github.com/solo-kingdom/uniface/pkg/dag/invocation/memory"
)

// LifecycleEvent 描述 App 装配过程中的一个成功生命周期事件。
type LifecycleEvent struct {
	Name          string
	EntityType    string
	SchemaVersion string
	UnitID        string
	GraphID       string
	GraphPath     string
}

// LifecycleHook 接收一个生命周期事件。
type LifecycleHook func(LifecycleEvent)

// Runtime 请求式 DAG 应用封装，持有独立 memory.Runtime 与图加载上下文。
type Runtime struct {
	rt       *invocationmemory.Runtime
	memOpts  []invocationmemory.Option
	graphDir string
	loadOpts loader.Options
	mu       sync.RWMutex
	loaded   map[string]string

	entityType    string
	schemaVersion string
	hooks         []LifecycleHook
}

// Option 修改 Runtime/App 配置。
type Option func(*Runtime)

// WithEntityType 设置 App 注册的实体类型名。
func WithEntityType(entityType string) Option {
	return func(r *Runtime) { r.entityType = entityType }
}

// WithSchemaVersion 设置 App 注册的 schema version。
func WithSchemaVersion(schemaVersion string) Option {
	return func(r *Runtime) { r.schemaVersion = schemaVersion }
}

// WithLifecycleHook 添加一个生命周期事件观察器。
func WithLifecycleHook(hook LifecycleHook) Option {
	return func(r *Runtime) {
		if hook != nil {
			r.hooks = append(r.hooks, hook)
		}
	}
}

// WithDebugLogger 将生命周期事件输出为中文调试日志。
func WithDebugLogger(logger *log.Logger) Option {
	return func(r *Runtime) {
		if logger == nil {
			return
		}
		r.hooks = append(r.hooks, func(event LifecycleEvent) {
			switch event.Name {
			case "app.created":
				logger.Printf("事件=App已创建 实体类型=%q schema版本=%q", event.EntityType, event.SchemaVersion)
			case "compute_unit.registered":
				logger.Printf("事件=Compute单元已注册 单元=%q", event.UnitID)
			case "graph.loaded":
				logger.Printf("事件=DAG图已加载 图ID=%q 图文件=%q", event.GraphID, event.GraphPath)
			}
		})
	}
}

// WithGraphDir 设置按 graph ID 加载图时使用的目录。
func WithGraphDir(dir string) Option {
	return func(r *Runtime) {
		r.graphDir = dir
	}
}

// WithLoaderDefaults 设置图文档缺省 entity_type 与 schema_version。
func WithLoaderDefaults(entityType, schemaVersion string) Option {
	return func(r *Runtime) {
		r.loadOpts.DefaultEntityType = entityType
		r.loadOpts.DefaultSchemaVersion = schemaVersion
	}
}

// WithMemoryOptions 透传底层 memory.Runtime / Engine 构造选项，避免被默认装配覆盖丢失。
func WithMemoryOptions(memOpts ...invocationmemory.Option) Option {
	return func(r *Runtime) {
		r.memOpts = append(r.memOpts, memOpts...)
	}
}

// WithEngineOptions 透传 dag.Option 至底层 Engine（如 EnableJournal、DrainMaxHops）。
func WithEngineOptions(opts ...dag.Option) Option {
	return func(r *Runtime) {
		r.memOpts = append(r.memOpts, invocationmemory.WithEngineOptions(opts...))
	}
}

// New 创建独立请求式 Runtime，不使用包级全局状态。
func New(opts ...Option) *Runtime {
	rt := &Runtime{
		loaded: map[string]string{},
	}
	for _, opt := range opts {
		opt(rt)
	}
	if rt.rt == nil {
		rt.rt = invocationmemory.New(rt.memOpts...)
	}
	return rt
}

// NewWithMemory 创建 Runtime 并传入 memory.Runtime 构造选项。
func NewWithMemory(memOpts ...invocationmemory.Option) *Runtime {
	return &Runtime{
		rt:      invocationmemory.New(memOpts...),
		memOpts: memOpts,
		loaded:  map[string]string{},
	}
}

// Memory 返回底层 memory.Runtime。
func (r *Runtime) Memory() *invocationmemory.Runtime { return r.rt }

// GraphDir 返回配置的图目录。
func (r *Runtime) GraphDir() string { return r.graphDir }

// LoadedGraphs 返回已加载图 ID 到文件路径的映射副本。
func (r *Runtime) LoadedGraphs() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]string, len(r.loaded))
	for k, v := range r.loaded {
		out[k] = v
	}
	return out
}

// recordLoaded 记录已加载图。
func (r *Runtime) recordLoaded(graphID, path string) {
	r.mu.Lock()
	r.loaded[graphID] = path
	r.mu.Unlock()
}

// publishLifecycle 安全地通知所有生命周期观察器；观察器 panic 不影响业务装配。
func (r *Runtime) publishLifecycle(event LifecycleEvent) {
	for _, hook := range r.hooks {
		func() {
			defer func() {
				_ = recover()
			}()
			hook(event)
		}()
	}
}

// Close 关闭运行时。
func (r *Runtime) Close() error {
	return r.rt.Close()
}

// String 返回简要描述。
func (r *Runtime) String() string {
	return fmt.Sprintf("app.Runtime(graphs=%d)", len(r.loaded))
}

// RegisterGraph 注册图规格（透传底层 Registry）。
func (r *Runtime) RegisterGraph(spec *dagv1.GraphSpec) error {
	return r.rt.RegisterGraph(spec)
}

// RegisterComputeUnitDef 注册计算单元定义（透传底层 Registry）。
func (r *Runtime) RegisterComputeUnitDef(def *dagv1.ComputeUnitDef) error {
	return r.rt.RegisterComputeUnitDef(def)
}

// RegisterComputeUnitImpl 注册已有定义的计算单元实现。
func (r *Runtime) RegisterComputeUnitImpl(unitID string, unit dag.ComputeUnit) error {
	return r.rt.RegisterComputeUnitImpl(unitID, unit)
}
