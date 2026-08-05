package dagbridge

import (
	"context"
	"errors"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
)

// RequestDecoder 将 RPC 请求解码为 DAG 输入。
type RequestDecoder[T any] func(*rpcserver.Request) (T, error)

// EntityIDGen 为每个请求生成非空 DAG 实体 ID。
type EntityIDGen func(*rpcserver.Request) (string, error)

// ResultMapper 将 DAG 调用结果映射为 RPC 响应。
type ResultMapper[T any] func(*app.Result[T]) *rpcserver.Response

// ErrorMapper 将解码、实体 ID 或调用错误映射为 RPC 响应。
type ErrorMapper func(error) *rpcserver.Response

// HandlerConfig 描述同步 DAG RPC handler 的协议策略。
type HandlerConfig[T any] struct {
	App       *app.App[T]
	GraphID   string
	Decode    RequestDecoder[T]
	EntityID  EntityIDGen
	MapResult ResultMapper[T]
	MapError  ErrorMapper
}

// Register 创建并注册一个同步 DAG handler。
func Register[T any](server rpcserver.Server, route rpcserver.Route, config HandlerConfig[T]) error {
	if server == nil {
		return errors.New("dagbridge: Server must not be nil")
	}
	handler, err := NewHandler(config)
	if err != nil {
		return err
	}
	return server.Handle(route, handler)
}

// NewHandler 创建一次 Invoke 的同步 DAG handler，但不注册路由。
func NewHandler[T any](config HandlerConfig[T]) (rpcserver.Handler, error) {
	if config.App == nil {
		return nil, errors.New("dagbridge: App must not be nil")
	}
	if config.GraphID == "" {
		return nil, errors.New("dagbridge: GraphID is required")
	}
	if config.Decode == nil {
		return nil, errors.New("dagbridge: Decode must not be nil")
	}
	if config.EntityID == nil {
		return nil, errors.New("dagbridge: EntityID must not be nil")
	}
	if config.MapResult == nil {
		return nil, errors.New("dagbridge: MapResult must not be nil")
	}
	if config.MapError == nil {
		return nil, errors.New("dagbridge: MapError must not be nil")
	}

	return func(ctx context.Context, req *rpcserver.Request) (*rpcserver.Response, error) {
		input, err := config.Decode(req)
		if err != nil {
			return config.MapError(err), nil
		}
		entityID, err := config.EntityID(req)
		if err != nil {
			return config.MapError(err), nil
		}
		if entityID == "" {
			return config.MapError(errors.New("dagbridge: generated entity ID is empty")), nil
		}
		result, err := config.App.Invoke(ctx, config.GraphID, entityID, input)
		if err != nil {
			return config.MapError(err), nil
		}
		return config.MapResult(result), nil
	}, nil
}

// StringHandlerConfig 描述 string 请求体便利 handler 的可覆盖策略。
type StringHandlerConfig struct {
	EntityID  EntityIDGen
	MapResult ResultMapper[string]
	MapError  ErrorMapper
}

// RegisterString 创建并注册一个以请求 body 为 string 输入的同步 DAG handler。
func RegisterString(
	server rpcserver.Server,
	route rpcserver.Route,
	a *app.App[string],
	graphID string,
	config StringHandlerConfig,
) error {
	if server == nil {
		return errors.New("dagbridge: Server must not be nil")
	}
	handler, err := NewStringHandler(a, graphID, config)
	if err != nil {
		return err
	}
	return server.Handle(route, handler)
}

// NewStringHandler 创建以请求 body 为 string 输入的同步 DAG handler。
//
// 默认仅将 COMPLETED 映射为 200 和结果值；其它终态与错误均返回不含内部详情的 500。
func NewStringHandler(a *app.App[string], graphID string, config StringHandlerConfig) (rpcserver.Handler, error) {
	if config.MapResult == nil {
		config.MapResult = defaultStringResultMapper
	}
	if config.MapError == nil {
		config.MapError = defaultErrorMapper
	}
	return NewHandler(HandlerConfig[string]{
		App:     a,
		GraphID: graphID,
		Decode: func(req *rpcserver.Request) (string, error) {
			if req == nil {
				return "", errors.New("dagbridge: request must not be nil")
			}
			return string(req.Body), nil
		},
		EntityID:  config.EntityID,
		MapResult: config.MapResult,
		MapError:  config.MapError,
	})
}

func defaultStringResultMapper(result *app.Result[string]) *rpcserver.Response {
	if result != nil && result.IsCompleted() {
		return &rpcserver.Response{StatusCode: 200, Body: []byte(result.Value)}
	}
	return defaultErrorMapper(errors.New("dagbridge: DAG did not complete"))
}

func defaultErrorMapper(error) *rpcserver.Response {
	return &rpcserver.Response{StatusCode: 500, Body: []byte("internal DAG error")}
}
