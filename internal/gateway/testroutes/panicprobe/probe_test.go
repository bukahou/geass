package panicprobe

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/server"
	_ "github.com/bukahou/geass/pkg/server/nethttp"
)

// startGatewayLike 按网关的方式起服务: 顶层 mux 上挂 Handler, 经 server.Run (nethttp, WithRouteNames) 监听本机空闲端口。
func startGatewayLike(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	mux := http.NewServeMux()
	mux.Handle(Path, Handler())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx, server.Config{Addr: addr}, mux, server.WithRouteNames()) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("ctx 取消后服务没有停")
		}
	})

	base := "http://" + addr
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get(base + "/health")
		if err == nil {
			_ = resp.Body.Close()
			return base
		}
		if time.Now().After(deadline) {
			t.Fatalf("5 秒内服务没起来: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// 经 pkg/server 的处理链: 处理函数里的 panic 变成 500 + internal 错误体, 而不是断开连接;
// 不出 panic 的请求照常 (不需要登录)。
func TestProbe_经服务端处理链返回5xx(t *testing.T) {
	base := startGatewayLike(t)

	resp, err := http.Get(base + Path + "?n=3")
	if err != nil {
		t.Fatalf("应拿到响应 (而不是连接被断开): %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 500 {
		t.Fatalf("状态码 %d, 期望 5xx; 响应 %s", resp.StatusCode, body)
	}
	var errBody struct{ Code string }
	if err := json.Unmarshal(body, &errBody); err != nil || errBody.Code != "internal" {
		t.Errorf("错误体 %s, 期望 code=internal", body)
	}

	for _, c := range []struct {
		query string
		want  int
	}{{"?n=1", http.StatusOK}, {"?n=0", http.StatusBadRequest}, {"?n=x", http.StatusBadRequest}} {
		resp, err := http.Get(base + Path + c.query)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: 状态码 %d, 期望 %d", c.query, resp.StatusCode, c.want)
		}
	}
}

// 对照: 不经 pkg/server 的处理链直接调路由, 同一请求是 panic —— 上面的 5xx 来自兜底中间件, 不是处理函数自己写的。
func TestProbe_对照_不经处理链时直接panic(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(Path, Handler())
	defer func() {
		if recover() == nil {
			t.Error("对照失效: 不经处理链时 n=3 应当 panic")
		}
	}()
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, Path+"?n=3", nil))
}
