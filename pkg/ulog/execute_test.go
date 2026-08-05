package ulog

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
)

func TestNewNilFallsBackToDefault(t *testing.T) {
	e := New(nil)
	if e == nil || e.Logger == nil {
		t.Fatal("New(nil) 应回退到非 nil logger")
	}
}

func TestExecutorInitializedInInit(t *testing.T) {
	if Executor == nil || Executor.Logger == nil {
		t.Fatal("init 后 Executor 应已用默认 log 初始化")
	}
	if Logger() == nil {
		t.Fatal("Logger() 不应返回 nil")
	}
}

func TestDoSuccessLogsStartAndComplete(t *testing.T) {
	var buf bytes.Buffer
	prev := Executor
	Executor = New(log.New(&buf, "", 0))
	t.Cleanup(func() { Executor = prev })

	got, err := Do("测试操作", func() (int, error) {
		return 42, nil
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if got != 42 {
		t.Fatalf("结果 = %d, want 42", got)
	}

	out := buf.String()
	if !strings.Contains(out, "事件=测试操作开始") {
		t.Fatalf("缺少开始日志: %q", out)
	}
	if !strings.Contains(out, "事件=测试操作完成") {
		t.Fatalf("缺少完成日志: %q", out)
	}
}

func TestDoFailureWrapsError(t *testing.T) {
	var buf bytes.Buffer
	prev := Executor
	Executor = New(log.New(&buf, "", 0))
	t.Cleanup(func() { Executor = prev })
	baseErr := errors.New("boom")

	_, err := Do("失败操作", func() (string, error) {
		return "", baseErr
	})
	if err == nil {
		t.Fatal("期望返回错误")
	}
	if !errors.Is(err, baseErr) {
		t.Fatalf("错误应包装原始错误: %v", err)
	}
	if !strings.Contains(err.Error(), "失败操作失败") {
		t.Fatalf("错误信息应含事件名: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "事件=失败操作失败") {
		t.Fatalf("缺少失败日志: %q", out)
	}
	if strings.Contains(out, "完成") {
		t.Fatalf("失败时不应打印完成日志: %q", out)
	}
}

func TestDoWithCustomExecutor(t *testing.T) {
	var buf bytes.Buffer
	executor := New(log.New(&buf, "", 0))

	got, err := DoWith(executor, "自定义执行器", func() (int, error) {
		return 7, nil
	})
	if err != nil {
		t.Fatalf("DoWith: %v", err)
	}
	if got != 7 {
		t.Fatalf("结果 = %d, want 7", got)
	}
	if !strings.Contains(buf.String(), "事件=自定义执行器开始") {
		t.Fatalf("缺少开始日志: %q", buf.String())
	}
}

func TestRunWithFields(t *testing.T) {
	var buf bytes.Buffer
	prev := Executor
	Executor = New(log.New(&buf, "", 0))
	t.Cleanup(func() { Executor = prev })

	err := Run("启动 HTTP 服务", func() error {
		return nil
	}, "监听地址", ":8086", "路由", "POST /echo")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	out := buf.String()
	wantStart := `事件=启动 HTTP 服务开始 监听地址=":8086" 路由="POST /echo"`
	wantComplete := `事件=启动 HTTP 服务完成 监听地址=":8086" 路由="POST /echo"`
	if !strings.Contains(out, wantStart) {
		t.Fatalf("缺少带字段的开始日志: %q", out)
	}
	if !strings.Contains(out, wantComplete) {
		t.Fatalf("缺少带字段的完成日志: %q", out)
	}
}

func TestRunFailureWrapsError(t *testing.T) {
	var buf bytes.Buffer
	prev := Executor
	Executor = New(log.New(&buf, "", 0))
	t.Cleanup(func() { Executor = prev })
	baseErr := errors.New("boom")

	err := Run("启动 HTTP 服务", func() error {
		return baseErr
	})
	if err == nil {
		t.Fatal("期望返回错误")
	}
	if !errors.Is(err, baseErr) {
		t.Fatalf("错误应包装原始错误: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "事件=启动 HTTP 服务失败") {
		t.Fatalf("缺少失败日志: %q", out)
	}
	if strings.Contains(out, "完成") {
		t.Fatalf("失败时不应打印完成日志: %q", out)
	}
}

func TestExecuteWithLoggingRunMethod(t *testing.T) {
	var buf bytes.Buffer
	executor := New(log.New(&buf, "", 0))

	err := executor.Run("方法调用", func() error { return nil })
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(buf.String(), "事件=方法调用完成") {
		t.Fatalf("缺少完成日志: %q", buf.String())
	}
}
