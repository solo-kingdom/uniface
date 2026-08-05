// daghttpbase 是一个不使用 DAG 引擎、与 example/daghttp 功能等价的 HTTP 示例。
//
// 它把 daghttp.hello → daghttp.echo 这条 echo 流水线折叠成一次普通函数调用，
// 直接挂到传输无关的 rpcserver.Server 上：POST /echo 接受 string body，返回
// "echo:hello, <body>"。
//
// 本示例刻意不引入任何 DAG / Engine / LineStore / Codec / Graph 概念，
// 用来做 daghttp 引擎开销的对照基准。详见 README.md 与 docs/benchmarks/daghttp-vs-daghttpbase.md。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	rpchttp "github.com/solo-kingdom/uniface/pkg/rpc/server/http"
	"github.com/solo-kingdom/uniface/pkg/ulog"
)

const defaultAddr = ":8088"

func main() {
	addr := flag.String("addr", defaultAddr, "监听地址")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := ulog.Run("运行 DAGHTTPBase 服务", func() error {
		return runDAGHTTPBase(ctx, *addr)
	}, "监听地址", *addr); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

// runDAGHTTPBase 装配并运行本示例的非 DAG HTTP 业务。
//
// 所有 handler 直接拼装在 Route 上；rpc/server/http 提供标准库监听。
func runDAGHTTPBase(ctx context.Context, addr string) error {
	service, err := ulog.Do("构建DAGHTTPBase应用", func() (rpcserver.Server, error) {
		return buildServer(addr, newDAGHTTPBaseConfig(addr).Routes)
	}, "监听地址", addr)
	if err != nil {
		return err
	}
	defer func() {
		_ = ulog.Run("关闭服务资源", service.Close)
	}()

	return ulog.Run("启动 HTTP 服务", func() error {
		return service.Start(ctx)
	}, "监听地址", addr, "路由", "POST /echo")
}

func buildServer(addr string, routes []stringRoute) (rpcserver.Server, error) {
	server := rpchttp.NewHTTPServer(addr)
	for _, route := range routes {
		if err := server.Handle(route.Route, route.Handle); err != nil {
			_ = server.Close()
			return nil, fmt.Errorf("注册路由 %s %s: %w", route.Route.Method, route.Route.Path, err)
		}
	}
	return server, nil
}
