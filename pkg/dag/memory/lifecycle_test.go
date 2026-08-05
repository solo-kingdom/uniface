package memory

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag"
	"github.com/solo-kingdom/uniface/pkg/dag/runtime"
	"github.com/solo-kingdom/uniface/pkg/dag/testpb"
)

func TestCommitHopIdempotent_JournalOnOff(t *testing.T) {
	for _, journalOn := range []bool{true, false} {
		t.Run(journalLabel(journalOn), func(t *testing.T) {
			store := NewLineStore()
			store.SetEnableJournal(journalOn)
			ctx := context.Background()
			ref := &dagv1.EntityRef{EntityId: "idem-" + journalLabel(journalOn)}
			req := &dagv1.StartInstanceRequest{
				Ref:            ref,
				TypeKey:        &dagv1.EntityTypeKey{EntityType: orderType, PayloadSchemaVersion: orderSchema},
				InitialPayload: orderAny(&testpb.Order{OrderId: "o-1"}),
				GraphVersion:   &dagv1.GraphVersion{GraphId: graphID, Version: graphVersion},
			}
			if _, err := store.CreateInstance(ctx, req, "validate"); err != nil {
				t.Fatal(err)
			}
			idem := runtime.HopIdempotencyKey(ref.EntityId, "validate", 0)
			commit := &dagv1.HopCommit{
				Ref:            ref,
				NodeId:         "validate",
				InputSequence:  0,
				IdempotencyKey: idem,
				NextNodeId:     "wait_approval",
				NextStatus:     dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING,
				JournalKind:    dagv1.JournalKind_JOURNAL_KIND_NODE_COMMITTED,
			}
			if err := store.CommitHop(ctx, commit); err != nil {
				t.Fatal(err)
			}
			inst1, _ := store.GetInstance(ctx, ref)
			if err := store.CommitHop(ctx, commit); err != nil {
				t.Fatal(err)
			}
			inst2, _ := store.GetInstance(ctx, ref)
			if inst1.Sequence != inst2.Sequence {
				t.Fatalf("idempotent CommitHop changed sequence: %d -> %d", inst1.Sequence, inst2.Sequence)
			}
			journal, err := store.ListJournal(ctx, ref)
			if err != nil {
				t.Fatal(err)
			}
			if journalOn {
				if len(journal) != 1 {
					t.Fatalf("journal on: want 1 entry, got %d", len(journal))
				}
			} else if len(journal) != 0 {
				t.Fatalf("journal off: want empty ListJournal, got %d", len(journal))
			}
		})
	}
}

func TestListJournal_EmptyWhenJournalDisabled(t *testing.T) {
	store := NewLineStore()
	store.SetEnableJournal(false)
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "j-off"}
	if _, err := store.CreateInstance(ctx, &dagv1.StartInstanceRequest{
		Ref:          ref,
		TypeKey:      &dagv1.EntityTypeKey{EntityType: orderType, PayloadSchemaVersion: orderSchema},
		GraphVersion: &dagv1.GraphVersion{GraphId: graphID, Version: graphVersion},
	}, "n1"); err != nil {
		t.Fatal(err)
	}
	if err := store.CommitHop(ctx, &dagv1.HopCommit{
		Ref:            ref,
		NodeId:         "n1",
		IdempotencyKey: "k1",
		NextNodeId:     "n2",
		NextStatus:     dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING,
		JournalKind:    dagv1.JournalKind_JOURNAL_KIND_NODE_COMMITTED,
	}); err != nil {
		t.Fatal(err)
	}
	journal, err := store.ListJournal(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(journal) != 0 {
		t.Fatalf("want empty journal, got %d", len(journal))
	}
}

func TestCommitHop_HotSpawnedRefs_JournalOff(t *testing.T) {
	store := NewLineStore()
	store.SetEnableJournal(false)
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "parent-hot"}
	if _, err := store.CreateInstance(ctx, &dagv1.StartInstanceRequest{
		Ref:          ref,
		TypeKey:      &dagv1.EntityTypeKey{EntityType: orderType, PayloadSchemaVersion: orderSchema},
		GraphVersion: &dagv1.GraphVersion{GraphId: graphID, Version: graphVersion},
	}, "spawn"); err != nil {
		t.Fatal(err)
	}
	spawned := []*dagv1.EntityRef{{EntityId: "c1"}, {EntityId: "c2"}, {EntityId: "c3"}}
	if err := store.CommitHop(ctx, &dagv1.HopCommit{
		Ref:            ref,
		NodeId:         "spawn",
		IdempotencyKey: "spawn-hot",
		NextNodeId:     "join",
		NextStatus:     dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING,
		Spawned:        spawned,
		JournalKind:    dagv1.JournalKind_JOURNAL_KIND_SPAWNED,
	}); err != nil {
		t.Fatal(err)
	}
	refs, err := store.ListSpawnedRefs(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 3 {
		t.Fatalf("hot spawnedRefs want 3, got %d", len(refs))
	}
	journal, _ := store.ListJournal(ctx, ref)
	if len(journal) != 0 {
		t.Fatalf("journal off should not append entries, got %d", len(journal))
	}
}

func TestDrainInstance_DoesNotAdvanceUnrelated(t *testing.T) {
	_, eng := setupEchoDrain(t)
	ctx := context.Background()
	refA := startEchoInstance(t, eng, "echo-a", "a")
	refB := startEchoInstance(t, eng, "echo-b", "b")

	inst, err := eng.DrainInstance(ctx, refA)
	if err != nil {
		t.Fatal(err)
	}
	if inst.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatalf("A status = %v", inst.Status)
	}
	other, err := eng.GetInstance(ctx, refB)
	if err != nil {
		t.Fatal(err)
	}
	if other.Status != dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING {
		t.Fatalf("unrelated B should remain RUNNING, got %v", other.Status)
	}
	if other.CurrentNodeId != "echo" {
		t.Fatalf("unrelated B node = %q, want echo", other.CurrentNodeId)
	}
}

func TestDrainInstance_SpawnJoinAlongEdges(t *testing.T) {
	_, store, eng, _, _ := setupDynamicJoinGraph(t, dagv1.JoinPolicy_JOIN_ALL_SUCCESS)
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "dyn-parent"}
	startInstance(t, eng, ref, "dynamic-join", "v1")

	inst, err := eng.DrainInstance(ctx, ref)
	if err != nil {
		t.Fatalf("DrainInstance: %v", err)
	}
	if inst.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatalf("parent status = %v, want COMPLETED", inst.Status)
	}
	// journal 默认开：spawned_refs 兼容
	journal, err := store.ListJournal(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	foundSpawn := false
	for _, e := range journal {
		if e.Kind == dagv1.JournalKind_JOURNAL_KIND_SPAWNED && len(e.SpawnedRefs) == 3 {
			foundSpawn = true
		}
	}
	if !foundSpawn {
		t.Fatal("expected SPAWNED journal with 3 refs when journal on")
	}
}

func TestDrainInstance_SpawnJoin_JournalOff(t *testing.T) {
	reg, store, _, _, _ := setupDynamicJoinGraph(t, dagv1.JoinPolicy_JOIN_ALL_SUCCESS)
	eng := NewEngine(reg, store, dag.WithEnableJournal(false))
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "dyn-parent-off"}
	startInstance(t, eng, ref, "dynamic-join", "v1")
	inst, err := eng.DrainInstance(ctx, ref, dag.WithEnableJournal(false))
	if err != nil {
		t.Fatalf("DrainInstance journal off: %v", err)
	}
	if inst.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatalf("status = %v, want COMPLETED", inst.Status)
	}
	journal, _ := store.ListJournal(ctx, ref)
	if len(journal) != 0 {
		t.Fatalf("journal off want empty, got %d", len(journal))
	}
}

func TestDrainInstance_ChildWaitingNoBusyLoop(t *testing.T) {
	reg, store, eng := setupSpawnWaitJoin(t)
	_ = store
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "parent-wait-child"}
	if _, err := eng.StartInstance(ctx, &dagv1.StartInstanceRequest{
		Ref:            ref,
		TypeKey:        &dagv1.EntityTypeKey{EntityType: echoType, PayloadSchemaVersion: echoSchema},
		InitialPayload: mustStringAny("x"),
		GraphVersion:   &dagv1.GraphVersion{GraphId: "spawn-wait-join", Version: "v1"},
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
	}); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var inst *dagv1.EntityInstance
	var err error
	go func() {
		inst, err = eng.DrainInstance(ctx, ref, dag.WithDrainMaxHops(50))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("DrainInstance busy-looped on child WAITING")
	}
	if err != nil && !errors.Is(err, dag.ErrDrainExceeded) {
		t.Fatalf("unexpected err: %v", err)
	}
	if inst == nil {
		t.Fatal("nil instance")
	}
	// 父应停在 JOIN/RUNNING 或因 hop 上限返回，不得死循环。
	_ = reg
}

func TestDrainChildrenFalse_EscapeHatch(t *testing.T) {
	_, _, eng, _, _ := setupDynamicJoinGraph(t, dagv1.JoinPolicy_JOIN_ALL_SUCCESS)
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "no-child-drain"}
	startInstance(t, eng, ref, "dynamic-join", "v1")
	inst, err := eng.DrainInstance(ctx, ref, dag.WithDrainChildren(false), dag.WithDrainMaxHops(8))
	if err != nil && !errors.Is(err, dag.ErrDrainExceeded) {
		t.Fatalf("err: %v", err)
	}
	if inst != nil && inst.Status == dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatal("WithDrainChildren(false) should not complete JOIN via child drain")
	}
}

func TestRunOnce_IsGlobalTick_NotUsedByDrain(t *testing.T) {
	_, eng := setupEchoDrain(t)
	ctx := context.Background()
	refA := startEchoInstance(t, eng, "tick-a", "a")
	refB := startEchoInstance(t, eng, "tick-b", "b")

	if err := eng.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	// RunOnce 推进全部 runnable
	a, _ := eng.GetInstance(ctx, refA)
	b, _ := eng.GetInstance(ctx, refB)
	if a.Status == dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING && a.CurrentNodeId == "echo" &&
		b.Status == dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING && b.CurrentNodeId == "echo" {
		// 可能一步未完成；再 tick
		_ = eng.RunOnce(ctx)
		a, _ = eng.GetInstance(ctx, refA)
		b, _ = eng.GetInstance(ctx, refB)
	}
	if a.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED || b.Status != dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED {
		t.Fatalf("RunOnce should advance all runnable; A=%v B=%v", a.Status, b.Status)
	}
}

func TestRunnableIndex_SkipsClosed(t *testing.T) {
	_, eng := setupEchoDrain(t)
	store := eng.store
	ctx := context.Background()
	ref := startEchoInstance(t, eng, "idx-1", "x")
	if _, err := eng.DrainInstance(ctx, ref); err != nil {
		t.Fatal(err)
	}
	// 再创建若干终态历史
	for i := 0; i < 5; i++ {
		r := startEchoInstance(t, eng, fmt.Sprintf("idx-done-%d", i), "x")
		if _, err := eng.DrainInstance(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	pending := startEchoInstance(t, eng, "idx-pending", "y")
	refs, err := store.ListRunnableInstances(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].EntityId != pending.EntityId {
		t.Fatalf("runnable index want only pending, got %#v (store size=%d)", refs, store.InstanceCount())
	}
}

func TestForgetInstance_Rules(t *testing.T) {
	_, eng := setupEchoDrain(t)
	ctx := context.Background()
	ref := startEchoInstance(t, eng, "forget-ok", "x")
	if _, err := eng.DrainInstance(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if err := eng.ForgetInstance(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.GetInstance(ctx, ref); !errors.Is(err, dag.ErrInstanceNotFound) {
		t.Fatalf("after Forget want not found, got %v", err)
	}

	waitRef := &dagv1.EntityRef{EntityId: "forget-wait"}
	_, _, waitEng, _, _ := setupGoldenPath(t)
	startOrder(t, waitEng, waitRef)
	for i := 0; i < 20; i++ {
		_ = waitEng.RunOnce(ctx)
		inst, _ := waitEng.GetInstance(ctx, waitRef)
		if inst.Status == dagv1.InstanceStatus_INSTANCE_STATUS_WAITING {
			break
		}
	}
	if err := waitEng.ForgetInstance(ctx, waitRef); err == nil || !errors.Is(err, dag.ErrForgetDenied) {
		t.Fatalf("WAITING Forget want ErrForgetDenied, got %v", err)
	}
	if _, err := waitEng.GetInstance(ctx, waitRef); err != nil {
		t.Fatal("WAITING instance must remain")
	}
}

func TestForgetInstance_ChildWhileParentActive(t *testing.T) {
	_, store, eng, _, _ := setupDynamicJoinGraph(t, dagv1.JoinPolicy_JOIN_ALL_SUCCESS)
	ctx := context.Background()
	ref := &dagv1.EntityRef{EntityId: "forget-parent"}
	startInstance(t, eng, ref, "dynamic-join", "v1")
	// 推进到 spawn 产生孩子
	_ = eng.ProcessOne(ctx, ref)
	child := &dagv1.EntityRef{EntityId: "pay-1"}
	// 让孩子完成
	for i := 0; i < 5; i++ {
		_ = eng.ProcessOne(ctx, child)
		inst, err := eng.GetInstance(ctx, child)
		if err != nil {
			t.Fatal(err)
		}
		if isTerminalStatus(inst.Status) {
			break
		}
	}
	if err := eng.ForgetInstance(ctx, child); err == nil || !errors.Is(err, dag.ErrForgetDenied) {
		t.Fatalf("active parent child Forget want denied, got %v", err)
	}
	if _, err := store.GetInstance(ctx, child); err != nil {
		t.Fatal("child must remain for JOIN")
	}
	// 父完成后可级联 Forget
	if _, err := eng.DrainInstance(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if err := eng.ForgetInstance(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.GetInstance(ctx, ref); !errors.Is(err, dag.ErrInstanceNotFound) {
		t.Fatal("parent should be forgotten")
	}
}

func journalLabel(on bool) string {
	if on {
		return "journal_on"
	}
	return "journal_off"
}

func setupSpawnWaitJoin(t *testing.T) (*Registry, *LineStore, *Engine) {
	t.Helper()
	reg := NewRegistry()
	store := NewLineStore()
	eng := NewEngine(reg, store)
	typeKey := &dagv1.EntityTypeKey{EntityType: echoType, PayloadSchemaVersion: echoSchema}
	if err := reg.RegisterEntityType(&dagv1.EntityTypeRegistration{
		TypeKey: typeKey, PayloadTypeUrl: echoPayloadURL,
	}); err != nil {
		t.Fatal(err)
	}
	always := &dagv1.Condition{Kind: &dagv1.Condition_Always{Always: true}}
	if err := reg.RegisterGraph(&dagv1.GraphSpec{
		Version:     &dagv1.GraphVersion{GraphId: "child-wait", Version: "v1"},
		EntryNodeId: "wait",
		Nodes: map[string]*dagv1.NodeDef{
			"wait": {
				NodeId: "wait", Kind: dagv1.NodeKind_NODE_KIND_WAIT,
				WaitConfig:  &dagv1.WaitNodeConfig{SignalName: "go", DefaultDeadlineSeconds: 3600},
				Transitions: []*dagv1.Transition{{TargetNodeId: "done", Condition: always}},
			},
			"done": {
				NodeId: "done", Kind: dagv1.NodeKind_NODE_KIND_TERMINAL,
				TerminalOutcome: dagv1.TerminalOutcome_TERMINAL_OUTCOME_SUCCESS,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterGraph(&dagv1.GraphSpec{
		Version:     &dagv1.GraphVersion{GraphId: "spawn-wait-join", Version: "v1"},
		EntryNodeId: "spawn",
		Nodes: map[string]*dagv1.NodeDef{
			"spawn": {
				NodeId: "spawn", Kind: dagv1.NodeKind_NODE_KIND_COMPUTE, UnitId: "spawn.wait.child",
				Transitions: []*dagv1.Transition{{TargetNodeId: "join", Condition: always}},
			},
			"join": {
				NodeId: "join", Kind: dagv1.NodeKind_NODE_KIND_JOIN,
				JoinSpec: &dagv1.JoinSpec{
					DynamicBarriers: []*dagv1.DynamicJoinBarrier{{
						CorrelationPrefix: "w-",
						ExpectedCount:     1,
					}},
				},
				Transitions: []*dagv1.Transition{{TargetNodeId: "done", Condition: always}},
			},
			"done": {
				NodeId: "done", Kind: dagv1.NodeKind_NODE_KIND_TERMINAL,
				TerminalOutcome: dagv1.TerminalOutcome_TERMINAL_OUTCOME_SUCCESS,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterComputeUnit(&dagv1.ComputeUnitDef{
		UnitId: "spawn.wait.child", InputTypeKey: typeKey, OutputTypeKeys: []*dagv1.EntityTypeKey{typeKey},
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterComputeUnitImpl("spawn.wait.child", &spawnOneWaitChildUnit{}); err != nil {
		t.Fatal(err)
	}
	return reg, store, eng
}

type spawnOneWaitChildUnit struct{}

func (u *spawnOneWaitChildUnit) Execute(_ context.Context, snapshot *dagv1.EntitySnapshot) (*dagv1.EntityMutation, error) {
	return &dagv1.EntityMutation{Intent: &dagv1.EntityMutation_Spawn{Spawn: &dagv1.SpawnList{
		Specs: []*dagv1.SpawnSpec{{
			Ref:            &dagv1.EntityRef{EntityId: "wait-child-1"},
			TypeKey:        snapshot.TypeKey,
			InitialPayload: snapshot.Payload,
			Graph:          &dagv1.GraphVersion{GraphId: "child-wait", Version: "v1"},
			CorrelationId:  "w-1",
		}},
	}}}, nil
}

var _ dag.ComputeUnit = (*spawnOneWaitChildUnit)(nil)
