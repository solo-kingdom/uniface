// daghttp 是一个使用公共 DAG 与 RPC API 的最小 HTTP 编排示例。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
	"github.com/solo-kingdom/uniface/pkg/ulog"
)

const (
	defaultAddr     = ":8086"
	defaultGraphDir = "example/daghttp/fixtures/graphs"
)

func main() {
	addr := flag.String("addr", defaultAddr, "监听地址")
	graphDir := flag.String("graph-dir", defaultGraphDir, "echo 图 fixture 目录")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := ulog.Run("运行 DAG HTTP 服务", func() error {
		return runDAGHTTP(ctx, *addr, *graphDir)
	}, "监听地址", *addr); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

// runDAGHTTP 装配并运行本示例的 DAG HTTP 业务。
func runDAGHTTP(ctx context.Context, addr, graphDir string) error {
	service, err := ulog.Do("构建DAG HTTP应用", func() (*httpapp.DAGHTTPApp[string], error) {
		return httpapp.BuildString(newDAGHTTPConfig(addr, graphDir, ulog.Logger()))
	}, "图目录", graphDir, "图ID", defaultGraphID)
	if err != nil {
		return err
	}
	defer func() {
		_ = ulog.Run("关闭服务资源", service.Close)
	}()

	return ulog.Run("启动 HTTP 服务", func() error {
		return service.Run(ctx)
	}, "监听地址", addr, "路由", "POST /echo")
}
