// Package ulog 提供绑定 logger 的执行辅助能力：执行操作并自动记录开始/完成/失败日志。
//
// 包名使用 ulog（而非 logging / logutil 等）以避免与标准库 log、常见第三方
// logging 包以及业务侧同名标识符冲突。
//
// 设计中踩过的坑（供后续改动参考）：
//
//  1. Go 不支持「带类型参数的方法」，不能写
//     func (e *ExecuteWithLogging) Do[T any](...)。
//     有返回值的泛型入口必须是包级函数（Do / DoWith）。
//
//  2. 仅返回 error、无业务结果的操作若硬套 Do[T]，调用方只能写 struct{} 占位，
//     API 很丑。应单独提供 Run / RunWith；struct{} 只留在包内部实现细节里。
//
//  3. 每次调用都手传默认执行器（形如 ulog.Run(ulog.Executor, ...)）冗余且易烦。
//     包级 Do / Run 应默认走 Executor；需要自定义 logger 时再用 DoWith / RunWith
//     或 (*ExecuteWithLogging).Run。
//
//  4. 生命周期日志（开始/完成/失败）应由 Do/Run 统一打出。调用方不要在回调内外
//     再手写同类 Printf；额外上下文用 fields 键值对附加到同一条日志上。
//
//  5. 失败也必须写 logger。defer 里常会丢弃 Close 一类错误（_ = Run(...)），
//     若只返回 error 不打日志，失败信息会静默丢失。
//
//  6. init 用 log.Default() 初始化 Executor；New(nil) 同样回退到 Default，
//     避免空指针。取默认 logger 用 Logger()，不要让业务到处碰 Executor.Logger。
package ulog

import (
	"fmt"
	"log"
	"strings"
)

// Executor 为包级默认执行器，在 init 中使用标准库 log.Default() 初始化。
var Executor *ExecuteWithLogging

func init() {
	Executor = New(log.Default())
}

// ExecuteWithLogging 是绑定 logger 的执行器，负责执行操作并自动记录生命周期日志。
type ExecuteWithLogging struct {
	Logger *log.Logger
}

// New 使用指定 logger 创建执行器；logger 为 nil 时回退到 log.Default()。
func New(logger *log.Logger) *ExecuteWithLogging {
	if logger == nil {
		logger = log.Default()
	}
	return &ExecuteWithLogging{Logger: logger}
}

// Logger 返回默认执行器绑定的 logger。
func Logger() *log.Logger {
	if Executor == nil || Executor.Logger == nil {
		return log.Default()
	}
	return Executor.Logger
}

// Do 使用默认 Executor 执行有返回值的 fn，并记录生命周期日志。
// 自定义执行器请使用 DoWith。仅返回 error 的操作请使用 Run。
func Do[T any](event string, fn func() (T, error), fields ...any) (T, error) {
	return DoWith(Executor, event, fn, fields...)
}

// Run 使用默认 Executor 执行仅返回 error 的 fn，并记录生命周期日志。
// 自定义执行器请使用 RunWith 或 (*ExecuteWithLogging).Run。
func Run(event string, fn func() error, fields ...any) error {
	return RunWith(Executor, event, fn, fields...)
}

// DoWith 使用指定执行器执行有返回值的 fn，并记录「开始 / 完成 / 失败」生命周期日志。
//
// fields 为可选的键值对（key, value, key, value...），会附加到开始/完成/失败日志中。
func DoWith[T any](e *ExecuteWithLogging, event string, fn func() (T, error), fields ...any) (T, error) {
	var zero T
	if e == nil {
		e = Executor
	}
	logger := e.Logger
	if logger == nil {
		logger = log.Default()
	}

	suffix := formatFields(fields...)
	logger.Printf("事件=%s开始%s", event, suffix)

	result, err := fn()
	if err != nil {
		logger.Printf("事件=%s失败%s 错误=%v", event, suffix, err)
		return zero, fmt.Errorf("%s失败: %w", event, err)
	}

	logger.Printf("事件=%s完成%s", event, suffix)
	return result, nil
}

// RunWith 使用指定执行器执行仅返回 error 的 fn，并记录生命周期日志。
func RunWith(e *ExecuteWithLogging, event string, fn func() error, fields ...any) error {
	_, err := DoWith(e, event, func() (struct{}, error) {
		return struct{}{}, fn()
	}, fields...)
	return err
}

// Run 使用当前执行器执行仅返回 error 的 fn，并记录生命周期日志。
func (e *ExecuteWithLogging) Run(event string, fn func() error, fields ...any) error {
	return RunWith(e, event, fn, fields...)
}

// formatFields 将键值对格式化为 " key=%q|%v ..." 后缀。
func formatFields(fields ...any) string {
	if len(fields) == 0 {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(fields); i += 2 {
		key := fmt.Sprint(fields[i])
		b.WriteByte(' ')
		b.WriteString(key)
		if i+1 >= len(fields) {
			break
		}
		b.WriteByte('=')
		switch v := fields[i+1].(type) {
		case string:
			b.WriteString(fmt.Sprintf("%q", v))
		default:
			b.WriteString(fmt.Sprintf("%v", v))
		}
	}
	return b.String()
}
