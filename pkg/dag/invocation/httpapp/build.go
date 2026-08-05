package httpapp

import (
	"errors"
	"fmt"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	"github.com/solo-kingdom/uniface/pkg/rpc/server/dagbridge"
	rpchttp "github.com/solo-kingdom/uniface/pkg/rpc/server/http"
)

// ServerFactory 创建承载 DAG 应用的 RPC Server。
type ServerFactory func(addr string) rpcserver.Server

// Route 描述一个泛型同步 DAG HTTP 端点。
type Route[T any] struct {
	Route     rpcserver.Route
	GraphID   string
	Decode    dagbridge.RequestDecoder[T]
	EntityID  dagbridge.EntityIDGen
	MapResult dagbridge.ResultMapper[T]
	MapError  dagbridge.ErrorMapper
}

// Config 描述泛型同步 DAG HTTP 应用的声明式装配。
type Config[T any] struct {
	Addr          string
	Assembly      app.AssemblyConfig[T]
	Routes        []Route[T]
	ServerFactory ServerFactory
}

// Build 装配 DAG App、创建 Server 并注册所有泛型 DAG 路由。
//
// 未指定 ServerFactory 时使用标准库 HTTP Server。构建失败时会关闭已创建资源，
// 返回的错误保留构建与关闭错误。
func Build[T any](config Config[T]) (*DAGHTTPApp[T], error) {
	dagApp, err := app.Assemble(config.Assembly)
	if err != nil {
		return nil, fmt.Errorf("httpapp: assemble DAG App: %w", err)
	}
	service, err := composeCreated(dagApp, config.Addr, config.ServerFactory)
	if err != nil {
		return nil, err
	}
	for _, route := range config.Routes {
		if err := dagbridge.Register(service, route.Route, dagbridge.HandlerConfig[T]{
			App:       dagApp,
			GraphID:   route.GraphID,
			Decode:    route.Decode,
			EntityID:  route.EntityID,
			MapResult: route.MapResult,
			MapError:  route.MapError,
		}); err != nil {
			return nil, closeAfterBuildFailure(service, fmt.Errorf("httpapp: register route: %w", err))
		}
	}
	return service, nil
}

// StringRoute 描述一个以请求 body 为输入的 string DAG HTTP 端点。
type StringRoute struct {
	Route     rpcserver.Route
	GraphID   string
	EntityID  dagbridge.EntityIDGen
	MapResult dagbridge.ResultMapper[string]
	MapError  dagbridge.ErrorMapper
}

// StringConfig 描述 string 同步 DAG HTTP 应用的声明式装配。
type StringConfig struct {
	Addr          string
	Options       []app.Option
	Units         []app.Unit[string]
	GraphIDs      []string
	Routes        []StringRoute
	ServerFactory ServerFactory
}

// BuildString 装配 string DAG App、创建 Server 并注册所有 string DAG 路由。
//
// 它固定使用 app.StringCodec，并复用 dagbridge.RegisterString 的请求解码与默认映射。
func BuildString(config StringConfig) (*DAGHTTPApp[string], error) {
	dagApp, err := app.Assemble(app.AssemblyConfig[string]{
		Codec:    app.StringCodec{},
		Options:  config.Options,
		Units:    config.Units,
		GraphIDs: config.GraphIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("httpapp: assemble string DAG App: %w", err)
	}
	service, err := composeCreated(dagApp, config.Addr, config.ServerFactory)
	if err != nil {
		return nil, err
	}
	for _, route := range config.Routes {
		if err := dagbridge.RegisterString(service, route.Route, dagApp, route.GraphID, dagbridge.StringHandlerConfig{
			EntityID:  route.EntityID,
			MapResult: route.MapResult,
			MapError:  route.MapError,
		}); err != nil {
			return nil, closeAfterBuildFailure(service, fmt.Errorf("httpapp: register string route: %w", err))
		}
	}
	return service, nil
}

func composeCreated[T any](
	dagApp *app.App[T],
	addr string,
	serverFactory ServerFactory,
) (*DAGHTTPApp[T], error) {
	if serverFactory == nil {
		serverFactory = func(addr string) rpcserver.Server {
			return rpchttp.NewHTTPServer(addr)
		}
	}
	server := serverFactory(addr)
	service, err := Compose(dagApp, server)
	if err == nil {
		return service, nil
	}
	return nil, errors.Join(err, dagApp.Close())
}

func closeAfterBuildFailure[T any](service *DAGHTTPApp[T], buildErr error) error {
	return errors.Join(buildErr, service.Close())
}
