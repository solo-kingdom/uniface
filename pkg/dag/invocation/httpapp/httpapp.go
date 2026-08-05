// Package httpapp 提供同步 DAG 的 RPC 服务编排门面。
package httpapp

import (
	"context"
	"errors"
	"sync"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
)

// DAGHTTPApp 组合一个同步 DAG App 与传输无关的 RPC Server。
type DAGHTTPApp[T any] struct {
	dagApp *app.App[T]
	server rpcserver.Server

	closeOnce sync.Once
	closeErr  error
}

// Compose 组合一个已装配的同步 DAG App 与 RPC Server。
//
// 调用方负责在 Compose 前创建依赖时的失败回收；成功后由 DAGHTTPApp 统一关闭二者。
func Compose[T any](dagApp *app.App[T], server rpcserver.Server) (*DAGHTTPApp[T], error) {
	if dagApp == nil {
		return nil, errors.New("httpapp: DAG App must not be nil")
	}
	if server == nil {
		return nil, errors.New("httpapp: Server must not be nil")
	}
	return &DAGHTTPApp[T]{dagApp: dagApp, server: server}, nil
}

// New 创建一个同步 DAG HTTP 应用编排器。
//
// Deprecated: 使用 Compose 表达已装配依赖的组合语义，或使用 Build/BuildString 声明式构建应用。
func New[T any](dagApp *app.App[T], server rpcserver.Server) (*DAGHTTPApp[T], error) {
	return Compose(dagApp, server)
}

// Handle 向底层 RPC Server 注册路由。
func (a *DAGHTTPApp[T]) Handle(route rpcserver.Route, handler rpcserver.Handler) error {
	return a.server.Handle(route, handler)
}

// Run 启动底层 RPC Server，并阻塞至其退出。
func (a *DAGHTTPApp[T]) Run(ctx context.Context) error {
	return a.server.Start(ctx)
}

// Start 兼容 rpcserver.Server 的启动方法，等价于 Run。
func (a *DAGHTTPApp[T]) Start(ctx context.Context) error {
	return a.Run(ctx)
}

// Shutdown 请求底层 RPC Server 优雅停止。
func (a *DAGHTTPApp[T]) Shutdown(ctx context.Context) error {
	return a.server.Shutdown(ctx)
}

// Close 按 Server、DAG App 的顺序关闭所有资源。
//
// Close 可安全并发调用；底层资源最多各关闭一次，后续调用返回首次关闭结果。
func (a *DAGHTTPApp[T]) Close() error {
	a.closeOnce.Do(func() {
		serverErr := a.server.Close()
		appErr := a.dagApp.Close()
		a.closeErr = errors.Join(serverErr, appErr)
	})
	return a.closeErr
}
