package main

import (
	"log"
	"net/http"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation/httpapp"
	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
	"github.com/solo-kingdom/uniface/pkg/rpc/server/dagbridge"
)

const defaultGraphID = "echo"

// newDAGHTTPConfig 声明本示例的 DAG 装配与 echo HTTP 端点。
func newDAGHTTPConfig(addr, graphDir string, logger *log.Logger) httpapp.StringConfig {
	idGen := app.NewEntityIDGen("http")
	return httpapp.StringConfig{
		Addr: addr,
		Options: []app.Option{
			app.WithGraphDir(graphDir),
			app.WithEntityType("daghttp.Generic"),
			app.WithSchemaVersion("v1"),
			app.WithLoaderDefaults("daghttp.Generic", "v1"),
			app.WithDebugLogger(logger),
		},
		Units:    dagUnits(),
		GraphIDs: []string{defaultGraphID},
		Routes: []httpapp.StringRoute{
			{
				Route:     rpcserver.Route{Method: http.MethodPost, Path: "/echo"},
				GraphID:   defaultGraphID,
				EntityID:  func(*rpcserver.Request) (string, error) { return idGen.Next(), nil },
				MapResult: dagbridge.ResponseForTerminalResult,
			},
		},
	}
}
