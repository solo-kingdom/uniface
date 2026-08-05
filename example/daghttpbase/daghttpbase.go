package main

import (
	"context"
	"net/http"

	rpcserver "github.com/solo-kingdom/uniface/pkg/rpc/server"
)

// newDAGHTTPBaseConfig 声明本示例的非 DAG echo HTTP 装配。
//
// 与 example/daghttp/daghttp.go 完全对称：同样监听 POST /echo，同样对请求 body
// 做相同语义的字符串变换，但不依赖任何 DAG / Engine / LineStore / Codec / Graph
// 设施，handler 直接在 transport-agnostic 的 rpcserver.Handler 中完成全部工作。
func newDAGHTTPBaseConfig(addr string) stringConfig {
	return stringConfig{
		Addr: addr,
		Routes: []stringRoute{
			{
				Route: rpcserver.Route{Method: http.MethodPost, Path: "/echo"},
				// 与 example/daghttp 完全等价：把 body 当成 string 输入，
				// 跑完 hello→echo 后回写。唯一的差别是不进入 DAG 引擎。
				Handle: echoStringHandler,
			},
		},
	}
}

// echoStringHandler 是 example/daghttp 中 daghttp.helloFunc+daghttp.echoFunc 的非 DAG 等价物。
//
// 不做 codec 转换、不构造 DAG 实体引用、不进入引擎 Start/Drain 流程、不读 snapshot，
// 仅根据请求 body 直接算出最终响应字符串。错误始终为 nil；body 为空时返回空串，
// 与 daghttp 在 StringCodec 下的解码一致（空 payload 仍可走 hello→echo）。
func echoStringHandler(_ context.Context, req *rpcserver.Request) (*rpcserver.Response, error) {
	out, err := echoSteps(context.Background(), string(req.Body))
	if err != nil {
		// 与 daghttp 同步：handler 错误返回 500 + err.Error()。
		return &rpcserver.Response{StatusCode: http.StatusInternalServerError, Body: []byte(err.Error())}, nil
	}
	return &rpcserver.Response{StatusCode: http.StatusOK, Body: []byte(out)}, nil
}

// stringRoute 描述一个以请求 body 作为 string 输入的最小 HTTP 端点。
type stringRoute struct {
	Route  rpcserver.Route
	Handle rpcserver.Handler
}

// stringConfig 是 example/daghttpbase 的最小声明式装配：
// 监听地址 + 一组直接路由；不使用任何 DAG 抽象。
type stringConfig struct {
	Addr          string
	Routes        []stringRoute
	ServerFactory func(addr string) rpcserver.Server
}
