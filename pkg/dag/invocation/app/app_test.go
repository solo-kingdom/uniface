package app_test

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
)

func TestStringCodec(t *testing.T) {
	codec := app.StringCodec{}
	payload, err := codec.Encode("hello")
	if err != nil {
		t.Fatal(err)
	}
	if payload.TypeUrl != app.StringPayloadTypeURL {
		t.Fatalf("type URL = %q", payload.TypeUrl)
	}
	value, err := codec.Decode(&dagv1.EntitySnapshot{Payload: payload})
	if err != nil || value != "hello" {
		t.Fatalf("decoded value=%q err=%v", value, err)
	}
	if _, err := codec.Decode(nil); err == nil {
		t.Fatal("expected nil snapshot error")
	}
}

func TestNewAppAndRegisterUnit(t *testing.T) {
	a, err := app.NewApp[string](app.StringCodec{},
		app.WithEntityType("test.Generic"), app.WithSchemaVersion("v2"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if got := a.TypeKey().EntityType; got != "test.Generic" {
		t.Fatalf("entity type = %q", got)
	}
	if err := a.RegisterUnit(app.Unit[string]{
		ID:   "test.echo",
		Func: func(_ context.Context, in string) (string, error) { return "echo:" + in, nil },
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Memory().Registry().GetComputeUnit("test.echo"); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleEvents(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "echo.yaml"), []byte(`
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
    outcome: success
`), 0o600); err != nil {
		t.Fatal(err)
	}

	var events []app.LifecycleEvent
	var logOutput bytes.Buffer
	logger := log.New(&logOutput, "", 0)
	a, err := app.Assemble(app.AssemblyConfig[string]{
		Codec: app.StringCodec{},
		Options: []app.Option{
			app.WithGraphDir(dir),
			app.WithEntityType("test.Generic"),
			app.WithSchemaVersion("v1"),
			app.WithLoaderDefaults("test.Generic", "v1"),
			app.WithLifecycleHook(func(event app.LifecycleEvent) {
				events = append(events, event)
			}),
			app.WithDebugLogger(logger),
		},
		Units: []app.Unit[string]{
			{ID: "test.echo", Func: func(_ context.Context, in string) (string, error) { return in, nil }},
		},
		GraphIDs: []string{"echo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	if got, want := len(events), 3; got != want {
		t.Fatalf("event count = %d, want %d", got, want)
	}
	if got, want := []string{events[0].Name, events[1].Name, events[2].Name},
		[]string{"app.created", "compute_unit.registered", "graph.loaded"}; !equalStrings(got, want) {
		t.Fatalf("event names = %v, want %v", got, want)
	}
	if events[0].EntityType != "test.Generic" || events[0].SchemaVersion != "v1" {
		t.Fatalf("app.created event = %#v", events[0])
	}
	if events[1].UnitID != "test.echo" {
		t.Fatalf("compute event = %#v", events[1])
	}
	if events[2].GraphID != "echo" || events[2].GraphPath != filepath.Join(dir, "echo.yaml") {
		t.Fatalf("graph event = %#v", events[2])
	}
	for _, text := range []string{"事件=App已创建", "事件=Compute单元已注册", "事件=DAG图已加载"} {
		if !strings.Contains(logOutput.String(), text) {
			t.Fatalf("log output missing %q: %s", text, logOutput.String())
		}
	}
}

func TestLifecycleHookPanicDoesNotBreakAssembly(t *testing.T) {
	a, err := app.NewApp[string](app.StringCodec{}, app.WithLifecycleHook(func(app.LifecycleEvent) {
		panic("diagnostic hook failure")
	}))
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer a.Close()
	if err := a.RegisterUnit(app.Unit[string]{
		ID:   "echo",
		Func: func(_ context.Context, in string) (string, error) { return in, nil },
	}); err != nil {
		t.Fatalf("RegisterUnit: %v", err)
	}
}

func TestLifecycleDefaultIsSilent(t *testing.T) {
	var output bytes.Buffer
	a, err := app.NewApp[string](app.StringCodec{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if output.Len() != 0 {
		t.Fatalf("unexpected lifecycle output: %q", output.String())
	}
}

func TestLifecycleDoesNotPublishFailedUnit(t *testing.T) {
	var events []app.LifecycleEvent
	a, err := app.NewApp[string](app.StringCodec{}, app.WithLifecycleHook(func(event app.LifecycleEvent) {
		events = append(events, event)
	}))
	if err != nil {
		t.Fatal(err)
	}
	err = a.RegisterUnit(app.Unit[string]{ID: "bad"})
	if err == nil {
		t.Fatal("expected registration error")
	}
	for _, event := range events {
		if event.Name == "compute_unit.registered" {
			t.Fatalf("failed unit published success event: %#v", event)
		}
	}
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func TestRegisterUnitsFailureClosesRuntime(t *testing.T) {
	a, err := app.NewApp[string](app.StringCodec{})
	if err != nil {
		t.Fatal(err)
	}
	err = a.RegisterUnits([]app.Unit[string]{
		{ID: "first", Func: func(_ context.Context, in string) (string, error) { return in, nil }},
		{Func: func(_ context.Context, in string) (string, error) { return in, nil }},
		{ID: "after", Func: func(_ context.Context, in string) (string, error) { return in, nil }},
	})
	if err == nil {
		t.Fatal("expected registration error")
	}
	if _, err := a.Memory().Registry().GetComputeUnit("first"); err != nil {
		t.Fatalf("first unit should remain registered: %v", err)
	}
	if _, err := a.Memory().Registry().GetComputeUnit("after"); err == nil {
		t.Fatal("unit after failure should not be registered")
	}
	if _, err := a.Invoke(context.Background(), "missing", "e1", "x"); err == nil {
		t.Fatal("invoke on closed runtime should fail")
	}
}

func TestAssemble(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "echo.yaml"), []byte(`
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
    outcome: success
`), 0o600); err != nil {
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
	defer a.Close()

	if _, ok := a.LoadedGraphs()["echo"]; !ok {
		t.Fatal("echo graph was not loaded")
	}
	result, err := a.Invoke(context.Background(), "echo", "e1", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsCompleted() || result.Value != "echo:hello" {
		t.Fatalf("result = %#v, want completed echo result", result)
	}
}

func TestAssembleFailureClosesRuntime(t *testing.T) {
	t.Run("unit registration", func(t *testing.T) {
		_, err := app.Assemble(app.AssemblyConfig[string]{
			Codec: app.StringCodec{},
			Units: []app.Unit[string]{
				{ID: "first", Func: func(_ context.Context, in string) (string, error) { return in, nil }},
				{ID: "", Func: func(_ context.Context, in string) (string, error) { return in, nil }},
			},
		})
		if err == nil {
			t.Fatal("expected unit registration error")
		}
	})

	t.Run("graph loading", func(t *testing.T) {
		_, err := app.Assemble(app.AssemblyConfig[string]{
			Codec:    app.StringCodec{},
			Options:  []app.Option{app.WithGraphDir(t.TempDir())},
			GraphIDs: []string{"missing"},
		})
		if err == nil {
			t.Fatal("expected graph loading error")
		}
	})
}
