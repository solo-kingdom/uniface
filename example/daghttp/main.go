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
	rpchttp "github.com/solo-kingdom/uniface/pkg/rpc/server/http"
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

	// 步骤 1：创建业务 APP 实例，并装配本示例需要的 compute unit 与 DAG 图。
	// 接入方在这里替换实体类型、图目录和业务单元，业务 APP 不与进程入口共享状态。
	sa, err := newApp(graphDir, logger)
	if err != nil {
		return fmt.Errorf("装配 DAG: %w", err)
	}

	// 步骤 2：创建 HTTP Server。传输层只负责 HTTP 与统一 RPC 信封之间的适配。
	srv := rpchttp.NewHTTPServer(addr)
	service, err := httpapp.New(sa, srv)
	if err != nil {
		_ = sa.Close()
		return fmt.Errorf("创建 DAG HTTP 应用: %w", err)
	}
	defer func() {
		if err := service.Close(); err != nil {
			logger.Printf("事件=服务资源关闭失败 错误=%v", err)
			return
		}
		logger.Print("事件=服务资源已关闭")
	}()

	// 步骤 3：注册业务路由，将 HTTP 请求映射为一次同步 DAG 调用。
	if err := registerEchoRoute(service, sa, logger); err != nil {
		return fmt.Errorf("注册 echo 路由: %w", err)
	}

	// 步骤 4：开始监听；ctx 取消时 Server 会停止接收新请求并优雅排空。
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
