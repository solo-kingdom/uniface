package invocation_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation"
	"github.com/solo-kingdom/uniface/pkg/dag/memory"
)

func TestInvoke_ForgetOnTerminalDefault(t *testing.T) {
	inv := setupEcho(t)
	ref := &dagv1.EntityRef{EntityId: "forget-default"}
	res, err := inv.Invoke(context.Background(), &invocation.InvokeRequest{
		Ref:            ref,
		TypeKey:        invTypeKey(),
		InitialPayload: stringAny("hi"),
		GraphVersion:   invVersionRef(),
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Instance.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatalf("status = %v", res.Instance.Status)
	}
	if res.Snapshot == nil {
		t.Fatal("result snapshot must remain after Forget")
	}
	if _, err := inv.Engine().GetInstance(context.Background(), ref); !errors.Is(err, dag.ErrInstanceNotFound) {
		t.Fatalf("default ForgetOnTerminal: want not found, got %v", err)
	}
}

func TestInvoke_RetainWhenForgetDisabled(t *testing.T) {
	inv := setupEcho(t)
	ref := &dagv1.EntityRef{EntityId: "retain"}
	res, err := inv.Invoke(context.Background(), &invocation.InvokeRequest{
		Ref:            ref,
		TypeKey:        invTypeKey(),
		InitialPayload: stringAny("hi"),
		GraphVersion:   invVersionRef(),
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
		Options:        []dag.Option{dag.WithForgetOnTerminal(false)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Instance.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatal(res.Instance.Status)
	}
	if _, err := inv.Engine().GetInstance(context.Background(), ref); err != nil {
		t.Fatalf("Forget disabled: instance should remain: %v", err)
	}
}

func TestInvoke_WaitingDoesNotForget(t *testing.T) {
	inv := setupWait(t)
	ref := &dagv1.EntityRef{EntityId: "wait-keep"}
	res, err := inv.Invoke(context.Background(), &invocation.InvokeRequest{
		Ref:            ref,
		TypeKey:        invTypeKey(),
		GraphVersion:   &dagv1.GraphVersion{GraphId: "wait-graph", Version: invVersion},
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Instance.Status != dagv1.InstanceStatus_INSTANCE_STATUS_WAITING {
		t.Fatal(res.Instance.Status)
	}
	if _, err := inv.Engine().GetInstance(context.Background(), ref); err != nil {
		t.Fatalf("WAITING must not Forget: %v", err)
	}
}

func TestInvoke_DefaultJournalOff(t *testing.T) {
	inv := setupEcho(t)
	ref := &dagv1.EntityRef{EntityId: "j-default"}
	_, err := inv.Invoke(context.Background(), &invocation.InvokeRequest{
		Ref:            ref,
		TypeKey:        invTypeKey(),
		InitialPayload: stringAny("x"),
		GraphVersion:   invVersionRef(),
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
		Options:        []dag.Option{dag.WithForgetOnTerminal(false)},
	})
	if err != nil {
		t.Fatal(err)
	}
	journal, err := inv.Store().ListJournal(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(journal) != 0 {
		t.Fatalf("sync default journal off: want empty, got %d", len(journal))
	}
}

func TestInvoke_ExplicitJournalOn(t *testing.T) {
	inv := setupEcho(t)
	ref := &dagv1.EntityRef{EntityId: "j-on"}
	_, err := inv.Invoke(context.Background(), &invocation.InvokeRequest{
		Ref:            ref,
		TypeKey:        invTypeKey(),
		InitialPayload: stringAny("x"),
		GraphVersion:   invVersionRef(),
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
		Options: []dag.Option{
			dag.WithEnableJournal(true),
			dag.WithForgetOnTerminal(false),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	journal, err := inv.Store().ListJournal(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(journal) == 0 {
		t.Fatal("explicit journal on: want non-empty ListJournal")
	}
}

func TestInvoke_BurstNoStoreGrowth(t *testing.T) {
	inv := setupEcho(t)
	store, ok := inv.Store().(*memory.LineStore)
	if !ok {
		t.Fatal("expected memory.LineStore")
	}
	ctx := context.Background()
	const n = 50
	for i := 0; i < n; i++ {
		_, err := inv.Invoke(ctx, &invocation.InvokeRequest{
			Ref:            &dagv1.EntityRef{EntityId: fmt.Sprintf("burst-%d", i)},
			TypeKey:        invTypeKey(),
			InitialPayload: stringAny("x"),
			GraphVersion:   invVersionRef(),
			GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if store.InstanceCount() != 0 {
		t.Fatalf("after %d Invokes with Forget, store size = %d, want 0", n, store.InstanceCount())
	}
}

func TestCorrectnessMatrix_JournalForget(t *testing.T) {
	for _, journalOn := range []bool{true, false} {
		for _, forgetOn := range []bool{true, false} {
			name := fmt.Sprintf("journal_%v_forget_%v", journalOn, forgetOn)
			t.Run(name, func(t *testing.T) {
				inv := setupEcho(t)
				ref := &dagv1.EntityRef{EntityId: "matrix-" + name}
				res, err := inv.Invoke(context.Background(), &invocation.InvokeRequest{
					Ref:            ref,
					TypeKey:        invTypeKey(),
					InitialPayload: stringAny("m"),
					GraphVersion:   invVersionRef(),
					GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
					Options: []dag.Option{
						dag.WithEnableJournal(journalOn),
						dag.WithForgetOnTerminal(forgetOn),
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				if res.Instance.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
					t.Fatal(res.Instance.Status)
				}
				_, getErr := inv.Engine().GetInstance(context.Background(), ref)
				if forgetOn {
					if !errors.Is(getErr, dag.ErrInstanceNotFound) {
						t.Fatalf("forget on: want not found, got %v", getErr)
					}
				} else if getErr != nil {
					t.Fatalf("forget off: want instance, got %v", getErr)
				} else {
					journal, _ := inv.Store().ListJournal(context.Background(), ref)
					if journalOn && len(journal) == 0 {
						t.Fatal("journal on: want entries")
					}
					if !journalOn && len(journal) != 0 {
						t.Fatal("journal off: want empty")
					}
				}
			})
		}
	}
}
