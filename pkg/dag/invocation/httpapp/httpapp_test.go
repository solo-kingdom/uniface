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
	startCtx      context.Context
	shutdownCtx   context.Context
	startErr      error
	closeErr      error
	closeCalls    int
}

func (s *recordingServer) Handle(route rpcserver.Route, handler rpcserver.Handler) error {
	s.handleRoute = route
	s.handleHandler = handler
	return nil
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

func TestNewRejectsNilDependencies(t *testing.T) {
	server := &recordingServer{}
	if _, err := httpapp.New[string](nil, server); err == nil {
		t.Fatal("expected nil App error")
	}
	if _, err := httpapp.New[string](newApp(t), nil); err == nil {
		t.Fatal("expected nil Server error")
	}
}

func TestDelegatesHandleRunAndShutdown(t *testing.T) {
	a := newApp(t)
	server := &recordingServer{}
	service, err := httpapp.New(a, server)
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
	service, err := httpapp.New(a, server)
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
