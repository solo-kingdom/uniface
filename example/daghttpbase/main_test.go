package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	rpchttp "github.com/solo-kingdom/uniface/pkg/rpc/server/http"
)

func newTestServer(t *testing.T) (rpcserver.Server, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	srv := rpcserver.New(
		rpcserver.WithAddr(addr),
		rpcserver.WithTransport(rpchttp.NewTransport(rpchttp.WithListener(ln))),
	)
	cfg := newDAGHTTPBaseConfig(addr)
	for _, route := range cfg.Routes {
		if err := srv.Handle(route.Route, route.Handle); err != nil {
			t.Fatalf("注册路由失败: %v", err)
		}
	}
	return srv, addr
}

func TestEchoSteps(t *testing.T) {
	got, err := echoSteps(context.Background(), "hello")
	if err != nil {
		t.Fatalf("echoSteps: %v", err)
	}
	if got != "echo:hello, hello" {
		t.Fatalf("echoSteps = %q, want %q", got, "echo:hello, hello")
	}
}

func TestEchoHandlerParityWithDAGHTTP(t *testing.T) {
	srv, addr := newTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Start(ctx) }()
	defer func() { _ = srv.Shutdown(context.Background()) }()

	resp, err := http.Post("http://"+addr+"/echo", "text/plain", bytes.NewReader([]byte("hello")))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%q", resp.StatusCode, body)
	}
	if got, want := string(body), "echo:hello, hello"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func TestRoutingShapeMatchesDAGHTTP(t *testing.T) {
	// 与 example/daghttp 暴露的 Route 完全等价：POST /echo。
	cfg := newDAGHTTPBaseConfig("")
	if len(cfg.Routes) != 1 {
		t.Fatalf("routes = %d, want 1", len(cfg.Routes))
	}
	want := rpcserver.Route{Method: http.MethodPost, Path: "/echo"}
	if cfg.Routes[0].Route != want {
		t.Fatalf("route = %#v, want %#v", cfg.Routes[0].Route, want)
	}
}

func TestExampleDoesNotDependOnDAG(t *testing.T) {
	for _, name := range []string{"main.go", "daghttpbase.go", "units.go"} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("读取 %s: %v", name, err)
		}
		for _, forbidden := range []string{
			"github.com/solo-kingdom/uniface/pkg/dag",
			"github.com/solo-kingdom/uniface/api/dag",
			"github.com/solo-kingdom/uniface/pkg/dag/invocation",
			"github.com/solo-kingdom/uniface/lab/",
			"EntityRef",
			"GraphSpec",
			"ComputeUnitDef",
			"StartInstance",
			"DrainInstance",
			"EntityInstance",
			"EntitySnapshot",
		} {
			if strings.Contains(string(source), forbidden) {
				t.Fatalf("%s 不应包含 %q（daghttpbase 必须不依赖 DAG）", name, forbidden)
			}
		}
	}
}
