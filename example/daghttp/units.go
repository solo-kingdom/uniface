package main

import (
	"context"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
)

// dagUnits 返回仅供本示例 echo 图使用的 compute unit。
func dagUnits() []app.Unit[string] {
	return []app.Unit[string]{
		{ID: "daghttp.hello", Func: helloFunc},
		{ID: "daghttp.echo", Func: echoFunc},
	}
}

func helloFunc(_ context.Context, payload string) (string, error) {
	return "hello, " + payload, nil
}

func echoFunc(_ context.Context, payload string) (string, error) {
	return "echo:" + payload, nil
}
