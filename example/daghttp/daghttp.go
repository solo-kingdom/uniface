package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	"github.com/solo-kingdom/uniface/pkg/rpc/server/dagbridge"
	rpchttp "github.com/solo-kingdom/uniface/pkg/rpc/server/http"
)

const defaultGraphID = "echo"

// newApp 使用公共装配器完成本示例的 App[string]、业务单元与 echo 图装配。
func newApp(graphDir string, logger *log.Logger) (*app.App[string], error) {
	logger.Printf("事件=DAG装配开始 图目录=%q", graphDir)

	sa, err := app.Assemble(app.AssemblyConfig[string]{
		Codec: app.StringCodec{},
		Options: []app.Option{
			app.WithGraphDir(graphDir),
			app.WithEntityType("daghttp.Generic"),
			app.WithSchemaVersion("v1"),
			app.WithLoaderDefaults("daghttp.Generic", "v1"),
		},
		Units:    dagUnits(),
		GraphIDs: []string{defaultGraphID},
	})
	if err != nil {
		return nil, fmt.Errorf("应用装配: %w", err)
	}
	logger.Printf("事件=App已创建 实体类型=%q schema版本=%q", "daghttp.Generic", "v1")
	for _, unit := range dagUnits() {
		logger.Printf("事件=Compute单元已注册 单元=%q", unit.ID)
	}
	logger.Printf("事件=DAG图已加载 图ID=%q", defaultGraphID)
	return sa, nil
}

// newDAGHTTPServer 创建承载本示例业务路由的 HTTP Server。
func newDAGHTTPServer(addr string) rpcserver.Server {
	return rpchttp.NewHTTPServer(addr)
}

// registerEchoRoute 使用公共同步 bridge 把 echo 图注册到统一 RPC Server。
func registerEchoRoute(srv rpcserver.Server, sa *app.App[string], logger *log.Logger) error {
	idGen := sa.NewEntityIDGen("http")
	handler, err := dagbridge.NewStringHandler(sa, defaultGraphID, dagbridge.StringHandlerConfig{
		EntityID: func(*rpcserver.Request) (string, error) { return idGen.Next(), nil },
	})
	if err != nil {
		return fmt.Errorf("创建 echo handler: %w", err)
	}
	logger.Printf("事件=同步DAG路由已配置 路由=%q", "POST /echo")
	return srv.Handle(rpcserver.Route{Method: http.MethodPost, Path: "/echo"}, handler)
}
