package memory

import (
	"context"
	"fmt"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag"
)

const (
	defaultDrainFactor      = 4
	defaultDrainAbsoluteMax = 1000
	defaultDrainMinHops     = 1
	drainFallbackMaxHops    = 100
)

// DrainInstance 对指定实例循环执行作用域调度步，直至终态、WAITING、无法继续推进、
// ctx 取消或 hop 上限耗尽。默认不调用全局 RunOnce。
func (e *Engine) DrainInstance(ctx context.Context, ref *dagv1.EntityRef, opts ...dag.Option) (*dagv1.EntityInstance, error) {
	if e.closed {
		return nil, dag.ErrStoreClosed
	}
	if ref == nil || ref.EntityId == "" {
		return nil, dag.ErrInstanceNotFound
	}

	o := e.drainOptions(opts...)
	maxHops := o.DrainMaxHops
	if maxHops <= 0 {
		maxHops = e.deriveDrainMaxHops(ctx, ref, o)
	}

	sched := NewScheduler(e.reg, e.store, e.resolver, o)
	hops := 0
	for {
		inst, err := e.store.GetInstance(ctx, ref)
		if err != nil {
			return nil, err
		}
		if drainDone(inst.Status) {
			return inst, nil
		}

		if err := ctx.Err(); err != nil {
			return inst, err
		}

		if hops >= maxHops {
			return inst, dag.NewDAGError("DrainInstance", ref, dag.ErrDrainExceeded)
		}

		progressed, used, err := e.drainStep(ctx, sched, ref, o, maxHops-hops)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				if latest, getErr := e.store.GetInstance(ctx, ref); getErr == nil {
					inst = latest
				}
				return inst, ctxErr
			}
			if latest, getErr := e.store.GetInstance(ctx, ref); getErr == nil {
				inst = latest
			}
			return inst, err
		}
		hops += used
		if used == 0 || !progressed {
			// 无进展（例如 JOIN 阻塞于子 WAITING）：停止空转，返回当前状态。
			if latest, getErr := e.store.GetInstance(ctx, ref); getErr == nil {
				return latest, nil
			}
			return inst, nil
		}
	}
}

// ProcessOne 仅调度指定 ref 一次（加实体锁）。
func (e *Engine) ProcessOne(ctx context.Context, ref *dagv1.EntityRef, opts ...dag.Option) error {
	if e.closed {
		return dag.ErrStoreClosed
	}
	if ref == nil || ref.EntityId == "" {
		return dag.ErrInstanceNotFound
	}
	o := e.drainOptions(opts...)
	sched := NewScheduler(e.reg, e.store, e.resolver, o)
	unlock := e.lockEntity(ref.EntityId)
	defer unlock()
	return sched.processInstance(ctx, ref)
}

// drainStep 推进 ref 一次，并在需要时沿边推进 runnable 子实例。
// 返回 whetherProgressed、消耗的 hop 数。
func (e *Engine) drainStep(ctx context.Context, sched *Scheduler, ref *dagv1.EntityRef, o *dag.Options, budget int) (bool, int, error) {
	if budget <= 0 {
		return false, 0, nil
	}
	before, err := e.store.GetInstance(ctx, ref)
	if err != nil {
		return false, 0, err
	}
	beforeSnap := instanceFingerprint(before)

	unlock := e.lockEntity(ref.EntityId)
	err = sched.processInstance(ctx, ref)
	unlock()
	if err != nil {
		return false, 0, err
	}
	used := 1
	progressed := false

	after, err := e.store.GetInstance(ctx, ref)
	if err != nil {
		return false, used, err
	}
	if instanceFingerprint(after) != beforeSnap {
		progressed = true
	}

	if !o.DrainChildren {
		return progressed, used, nil
	}

	children, err := e.drainChildRefs(ctx, after)
	if err != nil {
		return progressed, used, err
	}
	for _, child := range children {
		if used >= budget {
			break
		}
		if err := ctx.Err(); err != nil {
			return progressed, used, err
		}
		childBefore, err := e.store.GetInstance(ctx, child)
		if err != nil {
			continue
		}
		switch childBefore.Status {
		case dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING, dagv1.InstanceStatus_INSTANCE_STATUS_COMPENSATING:
		default:
			continue
		}
		fp := instanceFingerprint(childBefore)
		unlock := e.lockEntity(child.EntityId)
		err = sched.processInstance(ctx, child)
		unlock()
		used++
		if err != nil {
			return progressed, used, err
		}
		childAfter, getErr := e.store.GetInstance(ctx, child)
		if getErr == nil && instanceFingerprint(childAfter) != fp {
			progressed = true
		}
	}

	// 子推进后父可能已可 JOIN，再给父一次机会（计入预算）。
	if progressed && used < budget {
		parentBefore, err := e.store.GetInstance(ctx, ref)
		if err != nil {
			return progressed, used, err
		}
		if parentBefore.Status == dagv1.InstanceStatus_INSTANCE_STATUS_RUNNING {
			fp := instanceFingerprint(parentBefore)
			unlock := e.lockEntity(ref.EntityId)
			err = sched.processInstance(ctx, ref)
			unlock()
			used++
			if err != nil {
				return progressed, used, err
			}
			parentAfter, getErr := e.store.GetInstance(ctx, ref)
			if getErr == nil && instanceFingerprint(parentAfter) != fp {
				progressed = true
			}
		}
	}

	return progressed, used, nil
}

// drainChildRefs 收集 Drain 沿边应推进的子实例（热 spawnedRefs + JOIN 静态 barrier + correlation 前缀）。
func (e *Engine) drainChildRefs(ctx context.Context, parent *dagv1.EntityInstance) ([]*dagv1.EntityRef, error) {
	if parent == nil || parent.Ref == nil {
		return nil, nil
	}
	seen := map[string]struct{}{}
	var out []*dagv1.EntityRef

	add := func(ref *dagv1.EntityRef) {
		if ref == nil || ref.EntityId == "" {
			return
		}
		if _, ok := seen[ref.EntityId]; ok {
			return
		}
		seen[ref.EntityId] = struct{}{}
		out = append(out, ref)
	}

	spawned, err := e.store.ListSpawnedRefs(ctx, parent.Ref)
	if err != nil {
		return nil, err
	}
	for _, r := range spawned {
		add(r)
	}

	spec, err := e.reg.ResolveGraphForInstance(parent)
	if err != nil {
		return out, nil
	}
	node, ok := spec.Nodes[parent.CurrentNodeId]
	if !ok || node.Kind != dagv1.NodeKind_NODE_KIND_JOIN || node.JoinSpec == nil {
		return out, nil
	}
	join := node.JoinSpec
	for _, b := range join.Barriers {
		switch t := b.Target.(type) {
		case *dagv1.JoinBarrier_ChildEntityId:
			add(&dagv1.EntityRef{EntityId: t.ChildEntityId})
		case *dagv1.JoinBarrier_CorrelationId:
			ref, err := e.store.FindChildByCorrelation(parent.Ref, t.CorrelationId)
			if err == nil {
				add(ref)
			}
		}
	}
	for _, db := range join.DynamicBarriers {
		prefix := ""
		if db != nil {
			prefix = db.CorrelationPrefix
		}
		children, err := e.store.ListChildrenByCorrelationPrefix(parent.Ref, prefix)
		if err != nil {
			return nil, err
		}
		for _, c := range children {
			add(c.Ref)
		}
	}
	return out, nil
}

func instanceFingerprint(inst *dagv1.EntityInstance) string {
	if inst == nil {
		return ""
	}
	return fmt.Sprintf("%s\x00%s\x00%d", inst.CurrentNodeId, inst.Status.String(), inst.Sequence)
}

func drainDone(status dagv1.InstanceStatus) bool {
	switch status {
	case dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED,
		dagv1.InstanceStatus_INSTANCE_STATUS_FAILED,
		dagv1.InstanceStatus_INSTANCE_STATUS_COMPENSATED,
		dagv1.InstanceStatus_INSTANCE_STATUS_CANCELLED,
		dagv1.InstanceStatus_INSTANCE_STATUS_WAITING:
		return true
	default:
		return false
	}
}

func (e *Engine) deriveDrainMaxHops(ctx context.Context, ref *dagv1.EntityRef, o *dag.Options) int {
	absoluteMax := o.DrainAbsoluteMax
	if absoluteMax <= 0 {
		absoluteMax = defaultDrainAbsoluteMax
	}
	factor := o.DrainFactor
	if factor <= 0 {
		factor = defaultDrainFactor
	}
	minHops := o.DrainMinHops
	if minHops <= 0 {
		minHops = defaultDrainMinHops
	}

	fallback := drainFallbackMaxHops
	if fallback > absoluteMax {
		fallback = absoluteMax
	}

	inst, err := e.store.GetInstance(ctx, ref)
	if err != nil {
		return fallback
	}
	spec, err := e.reg.ResolveGraphForInstance(inst)
	if err != nil {
		return fallback
	}
	nodeCount := len(spec.Nodes)
	if nodeCount <= 0 {
		return fallback
	}

	derived := nodeCount * factor
	if derived < minHops {
		derived = minHops
	}
	if derived > absoluteMax {
		derived = absoluteMax
	}
	return derived
}

func (e *Engine) drainOptions(opts ...dag.Option) *dag.Options {
	base := dag.DefaultOptions()
	if e.opts != nil {
		*base = *e.opts
	}
	return base.Apply(opts...)
}
