package dagbridge_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	"github.com/solo-kingdom/uniface/pkg/rpc/server/dagbridge"
)

func mkResult(status dagv1.InstanceStatus, value string) *app.Result[string] {
	return &app.Result[string]{
		CallResult: app.CallResult{
			Instance: &dagv1.EntityInstance{Status: status},
		},
		Value: value,
	}
}

// TestResponseForTerminalResult_COMPLETED 验证 COMPLETED → 200 + Value。
func TestResponseForTerminalResult_COMPLETED(t *testing.T) {
	resp := dagbridge.ResponseForTerminalResult(mkResult(dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED, "echo:hello"))
	if resp.StatusCode != 200 {
		t.Fatalf("StatusCode = %d, want 200", resp.StatusCode)
	}
	if string(resp.Body) != "echo:hello" {
		t.Fatalf("Body = %q, want echo:hello", resp.Body)
	}
}

// TestResponseForTerminalResult_WAITING 验证 WAITING → 500，body 含 "WAITING"。
func TestResponseForTerminalResult_WAITING(t *testing.T) {
	resp := dagbridge.ResponseForTerminalResult(mkResult(dagv1.InstanceStatus_INSTANCE_STATUS_WAITING, "x"))
	if resp.StatusCode != 500 {
		t.Fatalf("StatusCode = %d, want 500", resp.StatusCode)
	}
	if !strings.Contains(string(resp.Body), "WAITING") {
		t.Fatalf("Body = %q, want to contain WAITING", resp.Body)
	}
}

// TestResponseForTerminalResult_FAILED 验证 FAILED → 500，body 含 "FAILED" 与 Value。
func TestResponseForTerminalResult_FAILED(t *testing.T) {
	resp := dagbridge.ResponseForTerminalResult(mkResult(dagv1.InstanceStatus_INSTANCE_STATUS_FAILED, "boom"))
	if resp.StatusCode != 500 {
		t.Fatalf("StatusCode = %d, want 500", resp.StatusCode)
	}
	body := string(resp.Body)
	if !strings.Contains(body, "FAILED") {
		t.Fatalf("Body = %q, want to contain FAILED", body)
	}
	if !strings.Contains(body, "boom") {
		t.Fatalf("Body = %q, want to contain boom", body)
	}
}

// TestResponseForTerminalResult_COMPENSATED 验证 COMPENSATED → 500，body 含状态名与 Value。
func TestResponseForTerminalResult_COMPENSATED(t *testing.T) {
	resp := dagbridge.ResponseForTerminalResult(mkResult(dagv1.InstanceStatus_INSTANCE_STATUS_COMPENSATED, "rolled-back"))
	if resp.StatusCode != 500 {
		t.Fatalf("StatusCode = %d, want 500", resp.StatusCode)
	}
	body := string(resp.Body)
	if !strings.Contains(body, "COMPENSATED") {
		t.Fatalf("Body = %q, want to contain COMPENSATED", body)
	}
	if !strings.Contains(body, "rolled-back") {
		t.Fatalf("Body = %q, want to contain rolled-back", body)
	}
}

// TestResponseForTerminalResult_CANCELLED 验证 CANCELLED → 500，body 含状态名与 Value。
func TestResponseForTerminalResult_CANCELLED(t *testing.T) {
	resp := dagbridge.ResponseForTerminalResult(mkResult(dagv1.InstanceStatus_INSTANCE_STATUS_CANCELLED, "user-cancel"))
	if resp.StatusCode != 500 {
		t.Fatalf("StatusCode = %d, want 500", resp.StatusCode)
	}
	body := string(resp.Body)
	if !strings.Contains(body, "CANCELLED") {
		t.Fatalf("Body = %q, want to contain CANCELLED", body)
	}
	if !strings.Contains(body, "user-cancel") {
		t.Fatalf("Body = %q, want to contain user-cancel", body)
	}
}

// TestResponseForTerminalResult_Nil 验证 nil 入参 → 500 + "nil dag result"，不 panic。
func TestResponseForTerminalResult_Nil(t *testing.T) {
	resp := dagbridge.ResponseForTerminalResult(nil)
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if resp.StatusCode != 500 {
		t.Fatalf("StatusCode = %d, want 500", resp.StatusCode)
	}
	if !strings.Contains(string(resp.Body), "nil dag result") {
		t.Fatalf("Body = %q, want to contain 'nil dag result'", resp.Body)
	}
}

func TestNewHandler(t *testing.T) {
	a := newEchoApp(t, "success")
	defer a.Close()

	var entityIDs []string
	h, err := dagbridge.NewHandler(dagbridge.HandlerConfig[string]{
		App:     a,
		GraphID: "echo",
		Decode: func(req *rpcserver.Request) (string, error) {
			return string(req.Body), nil
		},
		EntityID: func(*rpcserver.Request) (string, error) {
			id := "request-" + string(rune('1'+len(entityIDs)))
			entityIDs = append(entityIDs, id)
			return id, nil
		},
		MapResult: func(result *app.Result[string]) *rpcserver.Response {
			return &rpcserver.Response{StatusCode: 201, Body: []byte(result.Value)}
		},
		MapError: func(err error) *rpcserver.Response {
			return &rpcserver.Response{StatusCode: 400, Body: []byte(err.Error())}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"one", "two"} {
		resp, err := h(context.Background(), &rpcserver.Request{Body: []byte(body)})
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 201 || string(resp.Body) != "echo:"+body {
			t.Fatalf("response = %#v", resp)
		}
	}
	if len(entityIDs) != 2 || entityIDs[0] == entityIDs[1] {
		t.Fatalf("entity IDs = %v, want unique IDs", entityIDs)
	}
}

func TestNewHandlerMapsDecodeAndInvokeErrors(t *testing.T) {
	a := newEchoApp(t, "success")
	defer a.Close()

	mapError := func(err error) *rpcserver.Response {
		return &rpcserver.Response{StatusCode: 422, Body: []byte("mapped:" + err.Error())}
	}
	h, err := dagbridge.NewHandler(dagbridge.HandlerConfig[string]{
		App:       a,
		GraphID:   "echo",
		Decode:    func(*rpcserver.Request) (string, error) { return "", errors.New("invalid input") },
		EntityID:  func(*rpcserver.Request) (string, error) { return "request-1", nil },
		MapResult: func(*app.Result[string]) *rpcserver.Response { return nil },
		MapError:  mapError,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := h(context.Background(), &rpcserver.Request{})
	if err != nil || resp.StatusCode != 422 || string(resp.Body) != "mapped:invalid input" {
		t.Fatalf("decode response=%#v err=%v", resp, err)
	}

	h, err = dagbridge.NewHandler(dagbridge.HandlerConfig[string]{
		App:       a,
		GraphID:   "missing",
		Decode:    func(*rpcserver.Request) (string, error) { return "input", nil },
		EntityID:  func(*rpcserver.Request) (string, error) { return "request-2", nil },
		MapResult: func(*app.Result[string]) *rpcserver.Response { return nil },
		MapError:  mapError,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err = h(context.Background(), &rpcserver.Request{})
	if err != nil || resp.StatusCode != 422 || !strings.HasPrefix(string(resp.Body), "mapped:") {
		t.Fatalf("invoke response=%#v err=%v", resp, err)
	}
}

func TestNewStringHandlerDefaultsAndOverrides(t *testing.T) {
	a := newEchoApp(t, "failure")
	defer a.Close()

	h, err := dagbridge.NewStringHandler(a, "echo", dagbridge.StringHandlerConfig{
		EntityID: func(*rpcserver.Request) (string, error) { return "request-1", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := h(context.Background(), &rpcserver.Request{Body: []byte("secret")})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 500 || strings.Contains(string(resp.Body), "secret") {
		t.Fatalf("default response=%#v, must not expose payload", resp)
	}

	h, err = dagbridge.NewStringHandler(a, "echo", dagbridge.StringHandlerConfig{
		EntityID: func(*rpcserver.Request) (string, error) { return "request-2", nil },
		MapResult: func(*app.Result[string]) *rpcserver.Response {
			return &rpcserver.Response{StatusCode: 409, Body: []byte("custom terminal")}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err = h(context.Background(), &rpcserver.Request{})
	if err != nil || resp.StatusCode != 409 || string(resp.Body) != "custom terminal" {
		t.Fatalf("override response=%#v err=%v", resp, err)
	}
}

type registerServer struct {
	handleCalls int
}

func (s *registerServer) Handle(rpcserver.Route, rpcserver.Handler) error {
	s.handleCalls++
	return nil
}

func (s *registerServer) Start(context.Context) error    { return nil }
func (s *registerServer) Shutdown(context.Context) error { return nil }
func (s *registerServer) Close() error                   { return nil }

func TestRegister(t *testing.T) {
	a := newEchoApp(t, "success")
	defer a.Close()

	server := &registerServer{}
	err := dagbridge.Register(server, rpcserver.Route{Method: "POST", Path: "/echo"}, dagbridge.HandlerConfig[string]{
		App:       a,
		GraphID:   "echo",
		Decode:    func(*rpcserver.Request) (string, error) { return "", nil },
		EntityID:  func(*rpcserver.Request) (string, error) { return "request-1", nil },
		MapResult: func(*app.Result[string]) *rpcserver.Response { return &rpcserver.Response{} },
		MapError:  func(error) *rpcserver.Response { return &rpcserver.Response{} },
	})
	if err != nil {
		t.Fatal(err)
	}
	if server.handleCalls != 1 {
		t.Fatalf("Handle calls = %d, want 1", server.handleCalls)
	}
}

func TestRegisterInvalidConfigDoesNotRegister(t *testing.T) {
	a := newEchoApp(t, "success")
	defer a.Close()

	server := &registerServer{}
	err := dagbridge.Register(server, rpcserver.Route{}, dagbridge.HandlerConfig[string]{
		App:      a,
		GraphID:  "echo",
		EntityID: func(*rpcserver.Request) (string, error) { return "request-1", nil },
		MapResult: func(*app.Result[string]) *rpcserver.Response {
			return &rpcserver.Response{}
		},
		MapError: func(error) *rpcserver.Response { return &rpcserver.Response{} },
	})
	if err == nil {
		t.Fatal("expected invalid Decode error")
	}
	if server.handleCalls != 0 {
		t.Fatalf("Handle calls = %d, want 0", server.handleCalls)
	}
}

func TestRegisterString(t *testing.T) {
	a := newEchoApp(t, "success")
	defer a.Close()

	server := &registerServer{}
	err := dagbridge.RegisterString(server, rpcserver.Route{Method: "POST", Path: "/echo"}, a, "echo",
		dagbridge.StringHandlerConfig{
			EntityID: func(*rpcserver.Request) (string, error) { return "request-1", nil },
		})
	if err != nil {
		t.Fatal(err)
	}
	if server.handleCalls != 1 {
		t.Fatalf("Handle calls = %d, want 1", server.handleCalls)
	}
}

func newEchoApp(t *testing.T, outcome string) *app.App[string] {
	t.Helper()
	dir := t.TempDir()
	data := []byte(`
graph_id: echo
version: v1
entity_type: test.Generic
schema_version: v1
entry: echo
nodes:
  echo:
    kind: compute
    unit: test.echo
    transitions:
      - target: done
  done:
    kind: terminal
    outcome: ` + outcome + "\n")
	if err := os.WriteFile(filepath.Join(dir, "echo.yaml"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := app.Assemble(app.AssemblyConfig[string]{
		Codec: app.StringCodec{},
		Options: []app.Option{
			app.WithGraphDir(dir),
			app.WithEntityType("test.Generic"),
			app.WithLoaderDefaults("test.Generic", "v1"),
		},
		Units: []app.Unit[string]{
			{ID: "test.echo", Func: func(_ context.Context, in string) (string, error) { return "echo:" + in, nil }},
		},
		GraphIDs: []string{"echo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}
