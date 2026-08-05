package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	"github.com/solo-kingdom/uniface/pkg/rpc/server/dagbridge"
)

const defaultGraphID = "echo"

// newApp 使用公共装配器完成本示例的 App[string]、业务单元与 echo 图装配。
func newApp(graphDir string, logger *log.Logger) (*app.App[string], error) {
	sa, err := app.Assemble(app.AssemblyConfig[string]{
		Codec: app.StringCodec{},
		Options: []app.Option{
			app.WithGraphDir(graphDir),
			app.WithEntityType("daghttp.Generic"),
			app.WithSchemaVersion("v1"),
			app.WithLoaderDefaults("daghttp.Generic", "v1"),
			app.WithDebugLogger(logger),
		},
		Units:    dagUnits(),
		GraphIDs: []string{defaultGraphID},
	})
	if err != nil {
		return nil, fmt.Errorf("应用装配: %w", err)
	}
	return sa, nil
}

// registerEchoRoute 使用公共同步 bridge 把 echo 图注册到统一 RPC Server。
func registerEchoRoute(srv *httpapp.DAGHTTPApp[string], sa *app.App[string], logger *log.Logger) error {
	idGen := sa.NewEntityIDGen("http")
	err := dagbridge.RegisterString(srv, rpcserver.Route{Method: http.MethodPost, Path: "/echo"}, sa, defaultGraphID, dagbridge.StringHandlerConfig{
		EntityID:  func(*rpcserver.Request) (string, error) { return idGen.Next(), nil },
		MapResult: dagbridge.ResponseForTerminalResult,
	})
	if err != nil {
		return fmt.Errorf("注册 echo handler: %w", err)
	}
	logger.Printf("事件=同步DAG路由已配置 路由=%q", "POST /echo")
	return nil
}
