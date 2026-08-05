package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
)

type recordingServer struct {
	route   rpcserver.Route
	handler rpcserver.Handler
	closes  int
}

func (s *recordingServer) Handle(route rpcserver.Route, handler rpcserver.Handler) error {
	s.route = route
	s.handler = handler
	return nil
}

func (s *recordingServer) Start(context.Context) error    { return nil }
func (s *recordingServer) Shutdown(context.Context) error { return nil }
func (s *recordingServer) Close() error                   { s.closes++; return nil }

func TestUnits(t *testing.T) {
	hello, err := helloFunc(context.Background(), "hello")
	if err != nil {
		t.Fatalf("helloFunc: %v", err)
	}
	if hello != "hello, hello" {
		t.Fatalf("helloFunc = %q, want %q", hello, "hello, hello")
	}
	echo, err := echoFunc(context.Background(), hello)
	if err != nil {
		t.Fatalf("echoFunc: %v", err)
	}
	if echo != "echo:hello, hello" {
		t.Fatalf("echoFunc = %q, want %q", echo, "echo:hello, hello")
	}
}

func TestEchoGraphAndHandler(t *testing.T) {
	graphDir, err := filepath.Abs(filepath.Join("fixtures", "graphs"))
	if err != nil {
		t.Fatalf("解析 fixture 路径: %v", err)
	}
	logger := log.New(io.Discard, "", 0)
	sa, err := newApp(graphDir, logger)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}

	srv := &recordingServer{}
	service, err := httpapp.New(sa, srv)
	if err != nil {
		t.Fatalf("创建 DAG HTTP 应用: %v", err)
	}
	if err := registerEchoRoute(service, sa, logger); err != nil {
		t.Fatalf("registerEchoRoute: %v", err)
	}
	if srv.route != (rpcserver.Route{Method: http.MethodPost, Path: "/echo"}) {
		t.Fatalf("路由 = %#v, want POST /echo", srv.route)
	}

	resp, err := srv.handler(context.Background(), &rpcserver.Request{
		Method: http.MethodPost,
		Path:   "/echo",
		Body:   []byte("hello"),
	})
	if err != nil {
		t.Fatalf("处理 /echo: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态码 = %d, want %d; body=%q", resp.StatusCode, http.StatusOK, resp.Body)
	}
	if got, want := string(resp.Body), "echo:hello, hello"; got != want {
		t.Fatalf("响应 = %q, want %q", got, want)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("关闭 DAG HTTP 应用: %v", err)
	}
	if srv.closes != 1 {
		t.Fatalf("Server close calls = %d, want 1", srv.closes)
	}
}

func TestExampleDoesNotDependOnLab(t *testing.T) {
	for _, name := range []string{"main.go", "daghttp.go", "units.go"} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("读取 %s: %v", name, err)
		}
		for _, forbidden := range []string{
			"github.com/solo-kingdom/uniface/lab/",
			"LAB_",
			"type Runtime",
			"type Service",
			"type Config",
			"func Serve",
			"func LoadConfig",
		} {
			if strings.Contains(string(source), forbidden) {
				t.Fatalf("%s 不应包含 %q", name, forbidden)
			}
		}
	}
}
