package app

import (
	"context"
	"errors"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation"
	"google.golang.org/protobuf/proto"
)

// Call 描述一次类型无关的底层请求式调用。
type Call struct {
	GraphID      string
	GraphVersion string
	EntityID     string
	TypeKey      *dagv1.EntityTypeKey
}

// MessageCall 描述一次 protobuf message payload 请求式调用。
type MessageCall struct {
	GraphID      string
	GraphVersion string
	EntityID     string
	TypeKey      *dagv1.EntityTypeKey
	Input        proto.Message
}

// CallResult 封装底层 InvokeResult 的实例与 snapshot 信息。
type CallResult struct {
	Instance *dagv1.EntityInstance
	Snapshot *dagv1.EntitySnapshot
}

// Status 返回实例状态；Instance 为 nil 时返回 UNSPECIFIED。
func (r *CallResult) Status() dagv1.InstanceStatus {
	if r == nil || r.Instance == nil {
		return dagv1.InstanceStatus_INSTANCE_STATUS_UNSPECIFIED
	}
	return r.Instance.Status
}

// IsCompleted 报告实例是否处于 COMPLETED 终态。
func (r *CallResult) IsCompleted() bool {
	return r.Status() == dagv1.InstanceStatus_INSTANCE_STATUS_COMPLETED
}

// IsWaiting 报告实例是否处于 WAITING（同步调用不会继续等待外部 signal）。
func (r *CallResult) IsWaiting() bool {
	return r.Status() == dagv1.InstanceStatus_INSTANCE_STATUS_WAITING
}

// IsTerminal 报告实例是否处于终态。
func (r *CallResult) IsTerminal() bool {
	return invocation.IsTerminal(r.Status())
}

// TerminalErr 在失败终态时返回错误；COMPLETED 与 WAITING 等非失败状态返回 nil。
func (r *CallResult) TerminalErr() error {
	if r == nil {
		return errors.New("app: nil call result")
	}
	return invocation.TerminalError(r.Instance)
}

// Result 是泛型 payload 调用的结果；Value 仅在 COMPLETED 且解码成功时设置。
type Result[T any] struct {
	CallResult
	Value T
}

// Err 转发到底层 CallResult.TerminalErr()；COMPLETED / WAITING 等非失败状态返回 nil。
// 提供为 ResultSentinelWithErr 接口（lab/internal/web/api 定义）的可选方法。
func (r *Result[T]) Err() error {
	if r == nil {
		return errors.New("app: nil call result")
	}
	return r.CallResult.TerminalErr()
}

// Invoke 发起同步的同质 payload 调用。
func (a *App[T]) Invoke(ctx context.Context, graphID, entityID string, input T) (*Result[T], error) {
	if a == nil || a.Runtime == nil {
		return nil, errors.New("app: nil App")
	}
	if graphID == "" {
		return nil, errors.New("app: graphID is required")
	}
	if entityID == "" {
		return nil, errors.New("app: entityID is required")
	}
	req := &invocation.InvokeRequest{
		Ref:            &dagv1.EntityRef{EntityId: entityID},
		TypeKey:        a.typeKey,
		GraphVersion:   &dagv1.GraphVersion{GraphId: graphID, Version: "v1"},
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
	}
	if payload, err := a.codec.Encode(input); err != nil {
		return nil, err
	} else {
		req.InitialPayload = payload
	}
	raw, err := a.Runtime.rt.Invoker().Invoke(ctx, req)
	result := &Result[T]{CallResult: *callResultFrom(raw)}
	if raw != nil && result.IsCompleted() && raw.Snapshot != nil {
		value, decodeErr := a.codec.Decode(raw.Snapshot)
		if decodeErr != nil {
			return result, decodeErr
		}
		result.Value = value
	}
	return result, err
}

// InvokeMessage 发起 protobuf message 请求式调用，完成后将终态 payload 解码到 out。
//
// out 不可为 nil；仅在 COMPLETED 时尝试解码；失败终态与 WAITING 语义同 Invoke。
func (rt *Runtime) InvokeMessage(ctx context.Context, call *MessageCall, out proto.Message) (*CallResult, error) {
	if out == nil {
		return nil, errors.New("app: output message must not be nil")
	}
	req, err := buildMessageInvokeRequest(call)
	if err != nil {
		return nil, err
	}
	raw, err := rt.rt.Invoker().Invoke(ctx, req)
	result := callResultFrom(raw)
	if raw != nil && result.IsCompleted() && raw.Snapshot != nil {
		if decErr := invocation.UnmarshalSnapshot(raw.Snapshot, out); decErr != nil {
			return result, decErr
		}
	}
	return result, err
}

func buildMessageInvokeRequest(call *MessageCall) (*invocation.InvokeRequest, error) {
	if call == nil || call.EntityID == "" {
		return nil, errors.New("app: MessageCall.EntityID is required")
	}
	if call.TypeKey == nil {
		return nil, errors.New("app: MessageCall.TypeKey is required")
	}
	if call.GraphID == "" {
		return nil, errors.New("app: MessageCall.GraphID is required")
	}
	version := call.GraphVersion
	if version == "" {
		version = "v1"
	}
	req := &invocation.InvokeRequest{
		Ref:            &dagv1.EntityRef{EntityId: call.EntityID},
		TypeKey:        call.TypeKey,
		GraphVersion:   &dagv1.GraphVersion{GraphId: call.GraphID, Version: version},
		GraphPinPolicy: dagv1.GraphPinPolicy_GRAPH_PIN_ON_START,
	}
	if call.Input != nil {
		payload, err := invocation.MarshalAny(call.Input)
		if err != nil {
			return nil, err
		}
		req.InitialPayload = payload
	}
	return req, nil
}

func callResultFrom(raw *invocation.InvokeResult) *CallResult {
	if raw == nil {
		return &CallResult{}
	}
	return &CallResult{Instance: raw.Instance, Snapshot: raw.Snapshot}
}
