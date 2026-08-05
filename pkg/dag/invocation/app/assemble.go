package app

import "fmt"

// AssemblyConfig 描述同步 DAG 应用的显式装配配置。
//
// 调用方必须明确提供业务单元及待加载图 ID；装配器不会扫描目录或创建包级运行时。
type AssemblyConfig[T any] struct {
	Codec    Codec[T]
	Options  []Option
	Units    []Unit[T]
	GraphIDs []string
}

// Assemble 创建 App、注册单元并依次加载指定图。
//
// 任一注册或加载阶段失败时，已创建的 Runtime 会被关闭。
func Assemble[T any](config AssemblyConfig[T]) (*App[T], error) {
	a, err := NewApp(config.Codec, config.Options...)
	if err != nil {
		return nil, fmt.Errorf("app: create application: %w", err)
	}

	if err := a.RegisterUnits(config.Units); err != nil {
		_ = a.Close()
		return nil, fmt.Errorf("app: register units: %w", err)
	}
	for _, graphID := range config.GraphIDs {
		if _, err := a.LoadGraphID(graphID); err != nil {
			_ = a.Close()
			return nil, fmt.Errorf("app: load graph %q: %w", graphID, err)
		}
	}
	return a, nil
}
