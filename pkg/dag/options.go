package dag

import (
	"context"
	"net/http"
	"time"
)

// Options 引擎操作级配置。
//
// 底层 Engine/LineStore 默认偏保守：保留 journal、不自动 Forget、Drain 沿边推进子树。
// 同步 Invoker 路径会显式注入更激进的默认（关 journal + 终态 Forget），见 invocation 包。
type Options struct {
	DefaultRetryPolicy RetryOptions
	SchedulerInterval  time.Duration
	// HttpClientResolver 用于声明式 HttpUnit 解析服务实例。nil 时 HttpUnit 仅支持 url 直连。
	HttpClientResolver HttpClientResolver
	// DrainMaxHops >0 时覆盖 DrainInstance 的 hop 上限推导值。
	DrainMaxHops int
	// DrainFactor 推导 hop 上限时节点数系数，默认 4。
	DrainFactor int
	// DrainAbsoluteMax DrainInstance hop 绝对硬顶，默认 1000。
	DrainAbsoluteMax int
	// DrainMinHops 推导 hop 下限，默认 1。
	DrainMinHops int
	// EnableJournal 为 true 时 CommitHop 追加全量 LineJournalEntry（含 snapshot 深拷贝）。
	// 底层默认 true；关闭时仍维护热幂等键与热 spawnedRefs。
	EnableJournal bool
	// ForgetOnTerminal 为 true 时同步 Invoke 在成功读取终态后回收实例。
	// 底层默认 false（安全）；WAITING / 非终态禁止 Forget。
	ForgetOnTerminal bool
	// RetainOnFailure 为 true 时失败终态（FAILED/COMPENSATED/CANCELLED）不自动 Forget。
	// 默认 false（与 COMPLETED 同策略可回收）。
	RetainOnFailure bool
	// DrainChildren 为 true 时 DrainInstance 沿 parent→children 边推进子树。
	// 底层默认 true；设为 false 时调用方或 RunOnce Tick 负责推进孩子。
	DrainChildren bool
}

// RetryOptions 重试配置。
type RetryOptions struct {
	MaxAttempts int
}

// Option 修改 Options 的函数。
type Option func(*Options)

// Apply 应用选项。
func (o *Options) Apply(opts ...Option) *Options {
	for _, opt := range opts {
		opt(o)
	}
	return o
}

// DefaultOptions 返回底层偏保守的默认配置。
func DefaultOptions() *Options {
	return &Options{
		DefaultRetryPolicy: RetryOptions{MaxAttempts: 3},
		SchedulerInterval:  100 * time.Millisecond,
		EnableJournal:      true,
		ForgetOnTerminal:   false,
		RetainOnFailure:    false,
		DrainChildren:      true,
	}
}

// MergeOptions 合并多个选项。
func MergeOptions(opts ...Option) *Options {
	return DefaultOptions().Apply(opts...)
}

// WithMaxAttempts 设置默认最大重试次数。
func WithMaxAttempts(n int) Option {
	return func(o *Options) {
		o.DefaultRetryPolicy.MaxAttempts = n
	}
}

// WithSchedulerInterval 设置调度轮询间隔。
func WithSchedulerInterval(d time.Duration) Option {
	return func(o *Options) {
		o.SchedulerInterval = d
	}
}

// WithHttpClientResolver 注入声明式 HttpUnit 使用的服务实例解析器。
// 未注入时 HttpUnit 仅支持 url 直连；service 非空会在 Execute 时返回错误。
func WithHttpClientResolver(r HttpClientResolver) Option {
	return func(o *Options) {
		o.HttpClientResolver = r
	}
}

// WithDrainMaxHops 覆盖 DrainInstance 的 hop 上限（测试或特殊场景用）。
func WithDrainMaxHops(n int) Option {
	return func(o *Options) {
		o.DrainMaxHops = n
	}
}

// WithDrainFactor 设置 DrainInstance hop 上限推导系数（节点数 × 系数）。
func WithDrainFactor(n int) Option {
	return func(o *Options) {
		o.DrainFactor = n
	}
}

// WithDrainAbsoluteMax 设置 DrainInstance hop 绝对硬顶。
func WithDrainAbsoluteMax(n int) Option {
	return func(o *Options) {
		o.DrainAbsoluteMax = n
	}
}

// WithEnableJournal 控制是否追加全量 journal（含 snapshot 深拷贝）。
func WithEnableJournal(enable bool) Option {
	return func(o *Options) {
		o.EnableJournal = enable
	}
}

// WithForgetOnTerminal 控制终态实例是否在同步 Invoke 成功后自动 Forget。
func WithForgetOnTerminal(enable bool) Option {
	return func(o *Options) {
		o.ForgetOnTerminal = enable
	}
}

// WithRetainOnFailure 控制失败终态是否保留（不自动 Forget）。
func WithRetainOnFailure(retain bool) Option {
	return func(o *Options) {
		o.RetainOnFailure = retain
	}
}

// WithDrainChildren 控制 DrainInstance 是否沿边推进子实例。
// false 时 Drain 仅推进指定 ref，子树由调用方或 RunOnce 负责。
func WithDrainChildren(enable bool) Option {
	return func(o *Options) {
		o.DrainChildren = enable
	}
}

// HttpClientResolver 将服务名解析为 HTTP 客户端与 base URL。
//
// 定义在 dag 根包（而非 units 子包）以避免 options 与 units 之间的循环引用。
// 实现方通常包装 uniface.Balancer[http.Client]，详见 pkg/dag/units/balanceradapter。
type HttpClientResolver interface {
	ResolveClient(ctx context.Context, service string) (*http.Client, string, error)
}
