package app

import (
	"context"
	"errors"
	"fmt"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag"
)

// Unit 是同质 T→T 函数式 compute unit。
type Unit[T any] struct {
	ID   string
	Func func(context.Context, T) (T, error)
}

// App 是面向单一 payload 类型的同步 DAG 应用门面。
//
// App 适合同质同步调用；异构 payload、Signal/Saga 与复杂生命周期应直接使用
// Runtime 或底层 dag.Engine。
type App[T any] struct {
	*Runtime
	codec   Codec[T]
	typeKey *dagv1.EntityTypeKey
}

// NewApp 创建并注册由 codec 描述的实体类型。
func NewApp[T any](codec Codec[T], opts ...Option) (*App[T], error) {
	if codec == nil {
		return nil, errors.New("app: codec must not be nil")
	}
	rt := New(opts...)
	entityType := rt.entityType
	if entityType == "" {
		entityType = "app.Generic"
	}
	schemaVersion := rt.schemaVersion
	if schemaVersion == "" {
		schemaVersion = "v1"
	}
	if err := rt.rt.RegisterEntityTypeSimple(entityType, schemaVersion, codec.TypeURL()); err != nil {
		_ = rt.Close()
		return nil, fmt.Errorf("app: register entity type: %w", err)
	}
	a := &App[T]{
		Runtime: rt,
		codec:   codec,
		typeKey: &dagv1.EntityTypeKey{EntityType: entityType, PayloadSchemaVersion: schemaVersion},
	}
	rt.publishLifecycle(LifecycleEvent{
		Name:          "app.created",
		EntityType:    entityType,
		SchemaVersion: schemaVersion,
	})
	return a, nil
}

// TypeKey 返回应用绑定的实体类型键。
func (a *App[T]) TypeKey() *dagv1.EntityTypeKey { return a.typeKey }

// RegisterUnit 注册一个函数式 compute unit；失败时自动关闭 Runtime。
func (a *App[T]) RegisterUnit(unit Unit[T]) error {
	if err := a.registerUnit(unit); err != nil {
		_ = a.Runtime.Close()
		return err
	}
	a.publishLifecycle(LifecycleEvent{
		Name:   "compute_unit.registered",
		UnitID: unit.ID,
	})
	return nil
}

func (a *App[T]) registerUnit(unit Unit[T]) error {
	if unit.Func == nil {
		return errors.New("app: unit function must not be nil")
	}
	def := &dagv1.ComputeUnitDef{
		UnitId:          unit.ID,
		InputTypeKey:    a.typeKey,
		OutputTypeKeys:  []*dagv1.EntityTypeKey{a.typeKey},
		SideEffectClass: dagv1.SideEffectClass_SIDE_EFFECT_NONE,
	}
	return a.Runtime.rt.RegisterComputeUnitFull(def, &unitAdapter[T]{
		codec: a.codec, fn: unit.Func, typeKey: a.typeKey,
	})
}

// RegisterUnits 按顺序注册单元，首错停止且关闭 Runtime，不回滚已成功注册项。
func (a *App[T]) RegisterUnits(units []Unit[T]) error {
	for _, unit := range units {
		if err := a.RegisterUnit(unit); err != nil {
			return err
		}
	}
	return nil
}

type unitAdapter[T any] struct {
	codec   Codec[T]
	fn      func(context.Context, T) (T, error)
	typeKey *dagv1.EntityTypeKey
}

func (u *unitAdapter[T]) Execute(ctx context.Context, snapshot *dagv1.EntitySnapshot) (*dagv1.EntityMutation, error) {
	var input T
	var err error
	if snapshot != nil && snapshot.Payload != nil {
		input, err = u.codec.Decode(snapshot)
		if err != nil {
			return nil, err
		}
	}
	output, err := u.fn(ctx, input)
	if err != nil {
		return nil, err
	}
	payload, err := u.codec.Encode(output)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, errors.New("app: snapshot must not be nil")
	}
	return &dagv1.EntityMutation{
		Intent: &dagv1.EntityMutation_Update{
			Update: &dagv1.EntitySnapshot{
				Ref:      snapshot.Ref,
				TypeKey:  snapshot.TypeKey,
				Sequence: snapshot.Sequence + 1,
				Payload:  payload,
			},
		},
	}, nil
}

var _ dag.ComputeUnit = (*unitAdapter[string])(nil)
