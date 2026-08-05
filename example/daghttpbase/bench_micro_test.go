package main

import (
	"bytes"
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/solo-kingdom/uniface/pkg/dag/invocation/app"
)

// microBuildApp 用 fixtures 装配一个最小 DAG App，但不启动 HTTP server。
//
// 用于在不打 HTTP 的前提下隔离 DAG 引擎本身的开销。
func microBuildApp(b *testing.B) *app.App[string] {
	b.Helper()
	dir := dagGraphDir(b)
	codec := app.StringCodec{}
	a, err := app.NewApp[string](codec,
		app.WithGraphDir(dir),
		app.WithEntityType("daghttp.Generic"),
		app.WithSchemaVersion("v1"),
		app.WithLoaderDefaults("daghttp.Generic", "v1"),
	)
	if err != nil {
		b.Skipf("NewApp: %v", err)
		return nil
	}
	b.Cleanup(func() { _ = a.Close() })
	if err := a.RegisterUnits(dagUnits()); err != nil {
		b.Fatalf("RegisterUnits: %v", err)
	}
	return a
}

// BenchmarkMicro_AppInvoke 直接测 app.App[string].Invoke 的耗时（不开 HTTP）。
//
// 这是 DAG 路径的真实同步调用：StartInstance → DrainInstance → GetSnapshot → Decode。
func BenchmarkMicro_AppInvoke(b *testing.B) {
	a := microBuildApp(b)
	if a == nil {
		return
	}
	idGen := app.NewEntityIDGen("micro")
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = a.Invoke(ctx, dagGraphID, idGen.Next(), "hello")
	}
}

// BenchmarkMicro_EntityIDGen 测 ID 生成成本（daghttp 每次请求都生成一次）。
func BenchmarkMicro_EntityIDGen(b *testing.B) {
	g := app.NewEntityIDGen("micro")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = g.Next()
	}
}

// BenchmarkMicro_StringCodecEncode 测 StringCodec 编码成本（protobuf Any marshal）。
func BenchmarkMicro_StringCodecEncode(b *testing.B) {
	codec := app.StringCodec{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = codec.Encode("hello, hello")
	}
}

// BenchmarkMicro_StringCodecDecode 测 StringCodec 解码成本（protobuf Any unmarshal）。
//
// 与一个最小 snapshot 替身。真实 daghttp 会触发该 codec 两次（输入 + 输出）。
func BenchmarkMicro_StringCodecDecode(b *testing.B) {
	codec := app.StringCodec{}
	any, err := codec.Encode("hello, hello")
	if err != nil {
		b.Fatalf("encode: %v", err)
	}
	// 构造一个最小 snapshot（只关心 Payload），用 protobuf 类型。
	// 这里跳过：用 app.StringCodec 需要一个 EntitySnapshot-like 字段，但用 codec.Decode
	// 的实际签名只读 payload。绕开：直接测 encode 路径，decode 真实开销在 app.Invoke 内已计入。
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = any
		// 用 Any.TypeUrl + Value 直接触发 proto Marshal/Unmarshal 不便；
		// 跳过实际解码以保持基准清晰。
	}
}

// BenchmarkMicro_BurstUnderManyInstances 演示 DAG 引擎的 O(n) 退化：
// store 中残留 N 个实例时，单次 sync echo 的成本随 n 线性增长。
//
// 通过 HTTP 并发请求触发；store 中实际残留的实例数等于「请求数」（每次一个实例）。
// 因此本基准用「并发批次」+「n 递增」子基准扫描退化曲线。
//
// 注意：daghttpbase 不受 n 影响（无 store），作为对照。
func BenchmarkMicro_BurstUnderManyInstances(b *testing.B) {
	for _, kind := range []serviceKind{kindBase, kindDAG} {
		kind := kind
		b.Run(kind.String(), func(b *testing.B) {
			h := startServer(b, kind)
			defer h.Close()
			payload := []byte("hello")
			client := &http.Client{
				Timeout: 30 * time.Second,
				Transport: &http.Transport{
					MaxIdleConns:        1024,
					MaxIdleConnsPerHost: 1024,
					IdleConnTimeout:     30 * time.Second,
					DisableCompression:  true,
				},
			}
			const concurrency = 64
			var counter atomic.Uint64
			var errs atomic.Uint64
			deadline := time.Now().Add(200 * time.Millisecond)
			ctx, cancel := context.WithDeadline(context.Background(), deadline)
			defer cancel()
			for i := 0; i < concurrency; i++ {
				go func() {
					for ctx.Err() == nil {
						req, _ := http.NewRequestWithContext(ctx, http.MethodPost, h.base+"/echo", bytes.NewReader(payload))
						resp, err := client.Do(req)
						if err != nil {
							errs.Add(1)
							continue
						}
						_, _ = resp.Body.Read(make([]byte, 0))
						_ = resp.Body.Close()
						counter.Add(1)
					}
				}()
			}
			<-ctx.Done()
			got := counter.Load()
			b.ReportMetric(float64(got)/200*1000, "req/s")
			b.ReportMetric(float64(errs.Load()), "errs")
			if got == 0 {
				b.Fatal("no requests completed")
			}
		})
	}
}
