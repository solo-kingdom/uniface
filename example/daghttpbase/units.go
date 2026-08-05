package main

import (
	"context"
	"strings"
)

// echoSteps 把 example/daghttp 的 echo 图（daghttp.hello → daghttp.echo）折叠成
// 一段直接函数调用：在不使用 DAG 引擎的前提下输出同样的 "echo:hello, hello"。
//
//	输入  "hello"
//	中间  "hello, hello"
//	输出  "echo:hello, hello"
//
// 这样我们就可以在不做图编排的情况下，把相同的 /echo 行为暴露成 HTTP 端点。
func echoSteps(_ context.Context, payload string) (string, error) {
	after := "hello, " + payload // 对应 daghttp.helloFunc
	return "echo:" + after, nil  // 对应 daghttp.echoFunc
}

// trimMirror 给出图内不带前缀的对照版本，便于在 benchmark 里比较纯字符串开销。
func trimMirror(payload string) string {
	return strings.TrimPrefix(payload, "echo:")
}

var _ = trimMirror // 防止 unused warning（部分场景下保留以备调试）
