package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	rpchttp "github.com/solo-kingdom/uniface/pkg/rpc/server/http"
)

// baseHandler 暴露 daghttpbase 的纯 handler 等价物，供 side-by-side 基准复用。
func baseHandler(_ context.Context, req *rpcserver.Request) (*rpcserver.Response, error) {
	out, err := echoSteps(context.Background(), string(req.Body))
	if err != nil {
		return &rpcserver.Response{StatusCode: http.StatusInternalServerError, Body: []byte(err.Error())}, nil
	}
	return &rpcserver.Response{StatusCode: http.StatusOK, Body: []byte(out)}, nil
}

// dagGraphID 与 example/daghttp/fixtures/graphs/echo.yaml 中的 graph_id 对齐。
const dagGraphID = "echo"

// dagGraphDir 返回 example/daghttp/fixtures/graphs 的绝对路径。
//
// 若 fixtures 不存在（独立 checkout 或清理过中间产物），返回 "" 让基准跳过 DAG 路径；
// daghttpbase 自身永远不依赖 fixtures，可继续跑对照基准。
func dagGraphDir(tb testing.TB) string {
	tb.Helper()
	wd, err := os.Getwd()
	if err != nil {
		tb.Skipf("无法获取 cwd: %v", err)
		return ""
	}
	dir := filepath.Join(wd, "..", "daghttp", "fixtures", "graphs")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		tb.Skipf("DAG fixtures 不存在 (%s): %v；daghttpbase 路径仍可基准", dir, err)
		return ""
	}
	return dir
}

// dagUnits 复用 helloFunc / echoFunc，保持与 example/daghttp/units.go 等价的图节点。
func dagUnits() []app.Unit[string] {
	return []app.Unit[string]{
		{ID: "daghttp.hello", Func: helloFunc},
		{ID: "daghttp.echo", Func: echoFunc},
	}
}

// helloFunc / echoFunc 与 example/daghttp/units.go 等价，独立定义以避免 main 包导入循环。
func helloFunc(_ context.Context, payload string) (string, error) {
	return "hello, " + payload, nil
}
func echoFunc(_ context.Context, payload string) (string, error) {
	return "echo:" + payload, nil
}

// dagResultMapper 把 *app.Result[string] 终态映射为统一 rpcserver.Response，
// 语义与 dagbridge.ResponseForTerminalResult 一致。
func dagResultMapper(r *app.Result[string]) *rpcserver.Response {
	if r != nil && r.IsCompleted() {
		return &rpcserver.Response{StatusCode: http.StatusOK, Body: []byte(r.Value)}
	}
	return &rpcserver.Response{StatusCode: http.StatusInternalServerError, Body: []byte("internal DAG error")}
}

// serviceKind 标识一次基准运行所用的服务端点。
type serviceKind int

const (
	kindBase serviceKind = iota + 1
	kindDAG
)

func (k serviceKind) String() string {
	switch k {
	case kindBase:
		return "daghttpbase"
	case kindDAG:
		return "daghttp"
	default:
		return "unknown"
	}
}

// serverHandle 持有 baseURL、清理函数与服务种类，便于子基准共享。
type serverHandle struct {
	kind   serviceKind
	base   string
	client *http.Client
	close  func()
}

func (h *serverHandle) Close() { h.close() }

// startServer 装配指定种类的服务并返回已就绪的 serverHandle。
//
// 为了让两个端点真正可比（同一台机器、同一份 client、同一段 goroutine 调度），两边
// 都使用 127.0.0.1:0 监听、相同的 http.Client 配置，以及相同的 /echo 路由形状。
func startServer(b *testing.B, kind serviceKind) *serverHandle {
	b.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	closeFn := func() {}

	switch kind {
	case kindBase:
		srv := rpcserver.New(
			rpcserver.WithAddr(addr),
			rpcserver.WithTransport(rpchttp.NewTransport(rpchttp.WithListener(ln))),
		)
		if err := srv.Handle(rpcserver.Route{Method: http.MethodPost, Path: "/echo"}, baseHandler); err != nil {
			b.Fatalf("handle: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		go func() { _ = srv.Start(ctx) }()
		closeFn = func() {
			_ = srv.Shutdown(context.Background())
			cancel()
		}
	case kindDAG:
		idGen := app.NewEntityIDGen("http")
		cfg := httpapp.StringConfig{
			Addr: addr,
			Options: []app.Option{
				app.WithGraphDir(dagGraphDir(b)),
				app.WithEntityType("daghttp.Generic"),
				app.WithSchemaVersion("v1"),
				app.WithLoaderDefaults("daghttp.Generic", "v1"),
			},
			Units:    dagUnits(),
			GraphIDs: []string{dagGraphID},
			Routes: []httpapp.StringRoute{
				{
					Route:     rpcserver.Route{Method: http.MethodPost, Path: "/echo"},
					GraphID:   dagGraphID,
					EntityID:  func(*rpcserver.Request) (string, error) { return idGen.Next(), nil },
					MapResult: dagResultMapper,
				},
			},
			ServerFactory: func(string) rpcserver.Server {
				return rpcserver.New(
					rpcserver.WithAddr(addr),
					rpcserver.WithTransport(rpchttp.NewTransport(rpchttp.WithListener(ln))),
				)
			},
		}
		svc, err := httpapp.BuildString(cfg)
		if err != nil {
			_ = ln.Close()
			b.Fatalf("BuildString: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		go func() { _ = svc.Run(ctx) }()
		closeFn = func() {
			_ = svc.Shutdown(context.Background())
			cancel()
		}
	default:
		b.Fatalf("unknown service kind: %v", kind)
	}

	waitReady(addr, 2*time.Second)
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        1024,
			MaxIdleConnsPerHost: 1024,
			IdleConnTimeout:     30 * time.Second,
			DisableCompression:  true,
		},
	}
	return &serverHandle{kind: kind, base: "http://" + addr, client: client, close: closeFn}
}

// waitReady 通过 TCP 探测确认服务已监听。
func waitReady(addr string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// runRequest 发起一次 /echo 请求并返回响应状态码与错误。b.Fatalf 处理失败。
func runRequest(b *testing.B, h *serverHandle, body []byte) {
	req, err := http.NewRequest(http.MethodPost, h.base+"/echo", bytes.NewReader(body))
	if err != nil {
		b.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := h.client.Do(req)
	if err != nil {
		b.Fatalf("Do: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b.Fatalf("status = %d", resp.StatusCode)
	}
}

// BenchmarkCompare_HTTP 顺序请求对照：同一进程内顺序跑 base / DAG，给出 ns/op 差距。
func BenchmarkCompare_HTTP(b *testing.B) {
	payload := []byte("hello")
	for _, kind := range []serviceKind{kindBase, kindDAG} {
		kind := kind
		b.Run(kind.String(), func(b *testing.B) {
			h := startServer(b, kind)
			defer h.Close()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				runRequest(b, h, payload)
			}
		})
	}
}

// BenchmarkCompare_Parallel 并发请求对照（默认 GOMAXPROCS goroutines）。
func BenchmarkCompare_Parallel(b *testing.B) {
	payload := []byte("hello")
	for _, kind := range []serviceKind{kindBase, kindDAG} {
		kind := kind
		b.Run(kind.String(), func(b *testing.B) {
			h := startServer(b, kind)
			defer h.Close()
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					runRequest(b, h, payload)
				}
			})
		})
	}
}

// BenchmarkCompare_LargeBody 1 KiB body 对照。
func BenchmarkCompare_LargeBody(b *testing.B) {
	body := bytes.Repeat([]byte("x"), 1024)
	for _, kind := range []serviceKind{kindBase, kindDAG} {
		kind := kind
		b.Run(kind.String(), func(b *testing.B) {
			h := startServer(b, kind)
			defer h.Close()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				runRequest(b, h, body)
			}
		})
	}
}

// BenchmarkCompare_Burst 固定时长内的请求吞吐，输出 req/s 自定义指标。
func BenchmarkCompare_Burst(b *testing.B) {
	const (
		concurrency = 64
		duration    = 2 * time.Second
	)
	payload := []byte("hello")
	for _, kind := range []serviceKind{kindBase, kindDAG} {
		kind := kind
		b.Run(kind.String(), func(b *testing.B) {
			h := startServer(b, kind)
			defer h.Close()
			var counter atomic.Uint64
			var errs atomic.Uint64
			ctx, cancel := context.WithTimeout(context.Background(), duration)
			defer cancel()
			for i := 0; i < concurrency; i++ {
				go func() {
					for {
						if ctx.Err() != nil {
							return
						}
						req, _ := http.NewRequest(http.MethodPost, h.base+"/echo", bytes.NewReader(payload))
						resp, err := h.client.Do(req)
						if err != nil {
							errs.Add(1)
							continue
						}
						_, _ = io.Copy(io.Discard, resp.Body)
						_ = resp.Body.Close()
						counter.Add(1)
					}
				}()
			}
			<-ctx.Done()
			got := counter.Load()
			b.ReportMetric(float64(got)/duration.Seconds(), "req/s")
			b.ReportMetric(float64(errs.Load()), "errs")
			b.Logf("kind=%s concurrency=%d reqs=%d errs=%d throughput=%.0f req/s",
				kind, concurrency, got, errs.Load(), float64(got)/duration.Seconds())
			if got == 0 {
				b.Fatal("no requests completed")
			}
		})
	}
}

// BenchmarkBaseHandler_Direct 不走 HTTP，仅调用 handler 自身，用于基线隔离。
func BenchmarkBaseHandler_Direct(b *testing.B) {
	req := &rpcserver.Request{Body: []byte("hello")}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := baseHandler(context.Background(), req)
		if err != nil || resp == nil || string(resp.Body) != "echo:hello, hello" {
			b.Fatalf("resp=%v err=%v", resp, err)
		}
	}
}
