package httpapp_test

import (
	"context"
	"errors"
	"testing"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
)

type recordingServer struct {
	handleRoute   rpcserver.Route
	handleHandler rpcserver.Handler
	handleErr     error
	handleCalls   int
	startCtx      context.Context
	shutdownCtx   context.Context
	startErr      error
	closeErr      error
	closeCalls    int
}

func (s *recordingServer) Handle(route rpcserver.Route, handler rpcserver.Handler) error {
	s.handleCalls++
	s.handleRoute = route
	s.handleHandler = handler
	return s.handleErr
}

func (s *recordingServer) Start(ctx context.Context) error {
	s.startCtx = ctx
	return s.startErr
}

func (s *recordingServer) Shutdown(ctx context.Context) error {
	s.shutdownCtx = ctx
	return nil
}

func (s *recordingServer) Close() error {
	s.closeCalls++
	return s.closeErr
}

func newApp(t *testing.T) *app.App[string] {
	t.Helper()
	a, err := app.NewApp[string](app.StringCodec{})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestComposeRejectsNilDependencies(t *testing.T) {
	server := &recordingServer{}
	if _, err := httpapp.Compose[string](nil, server); err == nil {
		t.Fatal("expected nil App error")
	}
	if _, err := httpapp.Compose[string](newApp(t), nil); err == nil {
		t.Fatal("expected nil Server error")
	}
}

func TestDelegatesHandleRunAndShutdown(t *testing.T) {
	a := newApp(t)
	server := &recordingServer{}
	service, err := httpapp.Compose(a, server)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	route := rpcserver.Route{Method: "POST", Path: "/echo"}
	handler := func(context.Context, *rpcserver.Request) (*rpcserver.Response, error) {
		return &rpcserver.Response{StatusCode: 200}, nil
	}
	if err := service.Handle(route, handler); err != nil {
		t.Fatal(err)
	}
	if server.handleRoute != route || server.handleHandler == nil {
		t.Fatalf("Handle delegation = %#v, %v", server.handleRoute, server.handleHandler)
	}

	ctx := context.Background()
	if err := service.Run(ctx); err != nil || server.startCtx != ctx {
		t.Fatalf("Run err=%v ctx=%v", err, server.startCtx)
	}
	if err := service.Shutdown(ctx); err != nil || server.shutdownCtx != ctx {
		t.Fatalf("Shutdown err=%v ctx=%v", err, server.shutdownCtx)
	}
}

func TestCloseIsIdempotentAndPreservesServerError(t *testing.T) {
	a := newApp(t)
	serverErr := errors.New("server close failed")
	server := &recordingServer{closeErr: serverErr}
	service, err := httpapp.Compose(a, server)
	if err != nil {
		t.Fatal(err)
	}

	firstErr := service.Close()
	secondErr := service.Close()
	if !errors.Is(firstErr, serverErr) || !errors.Is(secondErr, serverErr) {
		t.Fatalf("close errors = %v, %v", firstErr, secondErr)
	}
	if firstErr != secondErr {
		t.Fatal("repeated Close must return the first result")
	}
	if server.closeCalls != 1 {
		t.Fatalf("server close calls = %d, want 1", server.closeCalls)
	}
}

func TestBuildRegistersGenericRoute(t *testing.T) {
	server := &recordingServer{}
	service, err := httpapp.Build(httpapp.Config[string]{
		Assembly: app.AssemblyConfig[string]{Codec: app.StringCodec{}},
		Routes: []httpapp.Route[string]{
			{
				Route:   rpcserver.Route{Method: "POST", Path: "/echo"},
				GraphID: "echo",
				Decode:  func(*rpcserver.Request) (string, error) { return "", nil },
				EntityID: func(*rpcserver.Request) (string, error) {
					return "request-1", nil
				},
				MapResult: func(*app.Result[string]) *rpcserver.Response { return &rpcserver.Response{} },
				MapError:  func(error) *rpcserver.Response { return &rpcserver.Response{} },
			},
		},
		ServerFactory: func(string) rpcserver.Server { return server },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if server.handleCalls != 1 || server.handleRoute.Path != "/echo" {
		t.Fatalf("registered routes = %d, %#v", server.handleCalls, server.handleRoute)
	}
}

func TestBuildStringRegistersRoute(t *testing.T) {
	server := &recordingServer{}
	service, err := httpapp.BuildString(httpapp.StringConfig{
		Routes: []httpapp.StringRoute{
			{
				Route:    rpcserver.Route{Method: "POST", Path: "/echo"},
				GraphID:  "echo",
				EntityID: func(*rpcserver.Request) (string, error) { return "request-1", nil },
			},
		},
		ServerFactory: func(string) rpcserver.Server { return server },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if server.handleCalls != 1 || server.handleRoute.Path != "/echo" {
		t.Fatalf("registered routes = %d, %#v", server.handleCalls, server.handleRoute)
	}
}

func TestBuildFailureClosesCreatedResources(t *testing.T) {
	handleErr := errors.New("register failed")
	closeErr := errors.New("server close failed")
	server := &recordingServer{handleErr: handleErr, closeErr: closeErr}
	_, err := httpapp.BuildString(httpapp.StringConfig{
		Routes: []httpapp.StringRoute{{
			Route:    rpcserver.Route{Path: "/echo"},
			GraphID:  "echo",
			EntityID: func(*rpcserver.Request) (string, error) { return "request-1", nil },
		}},
		ServerFactory: func(string) rpcserver.Server {
			return server
		},
	})
	if !errors.Is(err, handleErr) || !errors.Is(err, closeErr) {
		t.Fatalf("build error = %v, want joined registration and close errors", err)
	}
	if server.closeCalls != 1 {
		t.Fatalf("server close calls = %d, want 1", server.closeCalls)
	}
}
