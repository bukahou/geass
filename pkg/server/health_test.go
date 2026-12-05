package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// K8s 原生 grpc 探针的做法: gRPC over h2c 调 grpc.health.v1.Health/Check —— 必须回 SERVING,
// 且不落到业务 handler。用真 gRPC 客户端打真 h2c 服务, 与 kubelet 走同一种线协议。
func TestHealth_gRPC探针回SERVING(t *testing.T) {
	var reachedNext atomic.Bool
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reachedNext.Store(true) })

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Handler: withHealth(next), Protocols: protocols}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("健康检查失败: %v", err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("期望 SERVING, 实际 %v", resp.GetStatus())
	}
	if reachedNext.Load() {
		t.Fatal("健康检查不该落到业务 handler")
	}
}

// GET /health 给 HTTP 监控用; 其余请求原样交给业务 handler (阳性对照)。
func TestHealth_HTTP与透传(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	ts := httptest.NewServer(withHealth(next))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + healthPath)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		t.Fatalf("GET /health 期望 200 ok, 实际 %d %q", resp.StatusCode, body)
	}

	resp, err = http.Get(ts.URL + "/api/anime/1")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusTeapot {
		t.Fatalf("业务路径应交给业务 handler, 实际 %d", resp.StatusCode)
	}
}
