package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func newSpanRecorder(t *testing.T) (*tracetest.SpanRecorder, *sdktrace.TracerProvider) {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return recorder, provider
}

func spanAttr(s sdktrace.ReadOnlySpan, key attribute.Key) (string, bool) {
	for _, kv := range s.Attributes() {
		if kv.Key == key {
			return kv.Value.Emit(), true
		}
	}
	return "", false
}

// gatewayLike 搭出网关的嵌套形状: 外层按前缀分发 → 鉴权中间件 (复制请求, 可能提前回 401) → 最内层按完整模板注册的 ServeMux。
func gatewayLike() http.Handler {
	inner := http.NewServeMux()
	inner.HandleFunc("GET /api/v2/browse/movie/{id}/related", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	inner.HandleFunc("POST /api/v2/me/favorites", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v2/me/favorites" && r.Header.Get("Authorization") == "" {
				w.WriteHeader(http.StatusUnauthorized) // 不到达最内层路由
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), struct{}{}, "copied")))
		})
	}
	outer := http.NewServeMux()
	outer.Handle("/api/v2/", RecordRoute(inner)(auth(inner)))
	return outer
}

func serveOnce(t *testing.T, h http.Handler, method, path string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
}

// ⭐ 网关: 带编号的路径按路由模板命名 span 并带 http.route —— 编号不同的两次请求是同一个接口;
// 具体路径仍在 url.path。
func Test路由模板_带编号的路径归到同一个span名(t *testing.T) {
	recorder, provider := newSpanRecorder(t)
	h := withTracing(gatewayLike(), true)

	serveOnce(t, h, http.MethodGet, "/api/v2/browse/movie/30023/related")
	serveOnce(t, h, http.MethodGet, "/api/v2/browse/movie/150001/related")
	provider.ForceFlush(context.Background())

	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("应有 2 个 span, 实际 %d", len(spans))
	}
	paths := map[string]bool{}
	for _, s := range spans {
		if want := "GET /api/v2/browse/movie/{id}/related"; s.Name() != want {
			t.Errorf("span 名应为路由模板 %q, 实际 %q", want, s.Name())
		}
		if route, _ := spanAttr(s, "http.route"); route != "/api/v2/browse/movie/{id}/related" {
			t.Errorf("http.route 应为模板, 实际 %q", route)
		}
		p, _ := spanAttr(s, "url.path")
		paths[p] = true
	}
	if !paths["/api/v2/browse/movie/30023/related"] || !paths["/api/v2/browse/movie/150001/related"] {
		t.Errorf("具体路径应留在 url.path, 实际 %v", paths)
	}
}

// 鉴权中间件在到达最内层路由之前就回了 401: 仍按模板归到对应接口 (错误不能按编号 / 路径拆散)。
func Test路由模板_路由前被中间件拒绝也按模板命名(t *testing.T) {
	recorder, provider := newSpanRecorder(t)
	serveOnce(t, withTracing(gatewayLike(), true), http.MethodPost, "/api/v2/me/favorites")
	provider.ForceFlush(context.Background())

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != "POST /api/v2/me/favorites" {
		t.Fatalf("被拒请求的 span 名应为模板, 实际 %v", names(spans))
	}
	if route, _ := spanAttr(spans[0], "http.route"); route != "/api/v2/me/favorites" {
		t.Errorf("http.route 应为模板, 实际 %q", route)
	}
}

// 没匹配到任何路由 (扫描器乱打的路径): 按约定 span 名只用方法, 不带 http.route ——
// ⛔ 不能退回具体路径, 否则每个乱打的路径又是一个「接口」。
func Test路由模板_未匹配路由只用方法名(t *testing.T) {
	recorder, provider := newSpanRecorder(t)
	h := withTracing(gatewayLike(), true)
	serveOnce(t, h, http.MethodGet, "/api/v2/no/such/thing/123")
	serveOnce(t, h, http.MethodGet, "/wp-login.php")
	provider.ForceFlush(context.Background())

	for _, s := range recorder.Ended() {
		if s.Name() != "GET" {
			t.Errorf("未匹配路由的 span 名应只有方法, 实际 %q", s.Name())
		}
		if route, ok := spanAttr(s, "http.route"); ok {
			t.Errorf("未匹配路由不该带 http.route, 实际 %q", route)
		}
	}
}

// 内部服务 (Connect, 不开路由模板): span 名保持「方法 + 路径」。mux 上的模式只是服务前缀,
// ⛔ 不能拿它替换掉方法名。
func Test路由模板_内部Connect服务span名不变(t *testing.T) {
	recorder, provider := newSpanRecorder(t)
	mux := http.NewServeMux()
	mux.Handle("/media.voice.v1.VoiceService/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	serveOnce(t, withTracing(mux, false), http.MethodPost, "/media.voice.v1.VoiceService/GetByID")
	provider.ForceFlush(context.Background())

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != "POST /media.voice.v1.VoiceService/GetByID" {
		t.Fatalf("内部服务的 span 名应保持方法 + 完整路径, 实际 %v", names(spans))
	}
}

func names(spans []sdktrace.ReadOnlySpan) []string {
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = s.Name()
	}
	return out
}
