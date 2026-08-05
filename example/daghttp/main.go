// daghttp 是一个使用公共 DAG 与 RPC API 的最小 HTTP 编排示例。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
)

const (
	defaultAddr     = ":8086"
	defaultGraphDir = "example/daghttp/fixtures/graphs"
)

func main() {
	addr := flag.String("addr", defaultAddr, "监听地址")
	graphDir := flag.String("graph-dir", defaultGraphDir, "echo 图 fixture 目录")
	flag.Parse()

	logger := log.New(os.Stderr, "daghttp ", log.Ldate|log.Ltime|log.Lmicroseconds|log.LUTC)
	logger.Printf("事件=进程启动 监听地址=%q", *addr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := runDAGHTTP(ctx, *addr, *graphDir, logger); err != nil {
		logger.Printf("事件=服务异常退出 错误=%v", err)
		fmt.Fprintf(os.Stderr, "运行 DAG HTTP 服务: %v\n", err)
		os.Exit(1)
	}
	if ctx.Err() != nil {
		logger.Printf("事件=进程已优雅停止 原因=%v", ctx.Err())
		return
	}
	logger.Print("事件=进程已停止")
}

// runDAGHTTP 装配并运行本示例的 DAG HTTP 业务。
func runDAGHTTP(ctx context.Context, addr, graphDir string, logger *log.Logger) error {
	logger.Printf("事件=DAGHTTP启动配置 图目录=%q 图ID=%q", graphDir, defaultGraphID)

	service, err := httpapp.BuildString(newDAGHTTPConfig(addr, graphDir, logger))
	if err != nil {
		return fmt.Errorf("构建 DAG HTTP 应用: %w", err)
	}
	defer func() {
		if err := service.Close(); err != nil {
			logger.Printf("事件=服务资源关闭失败 错误=%v", err)
			return
		}
		logger.Print("事件=服务资源已关闭")
	}()

	logger.Printf("事件=DAGHTTP服务已启动 监听地址=%q 路由=%q", addr, "POST /echo")
	if err := service.Run(ctx); err != nil {
		return fmt.Errorf("启动 HTTP 服务: %w", err)
	}
	if ctx.Err() != nil {
		logger.Printf("事件=DAGHTTP服务已优雅停止 原因=%v", ctx.Err())
		return nil
	}
	logger.Print("事件=DAGHTTP服务已停止")
	return nil
}
