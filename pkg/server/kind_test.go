package server_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/bukahou/geass/pkg/server"
)

// fakeServer 记下自己是否被启动, 立即返回。
type fakeServer struct{ ran *string }

func (f fakeServer) Run(context.Context, server.Config, http.Handler) error {
	*f.ran = "ran"
	return nil
}

// 这个测试二进制里没有 _ import 任何真实实现, 默认 kind 由假实现占位。
var defaultRan, altRan string

func init() {
	server.Register(server.DefaultKind, func() server.Server { return fakeServer{ran: &defaultRan} })
	server.Register("fake-alt", func() server.Server { return fakeServer{ran: &altRan} })
}

func reset() { defaultRan, altRan = "", "" }

// 配了没注册的实现: Run 报错且不启动任何实现 (旧行为是悄悄跑默认实现, 启动日志却写着配的那个)。
func TestRun_未注册的kind拒绝启动(t *testing.T) {
	reset()
	err := server.Run(context.Background(), server.Config{}, http.NewServeMux(), server.WithKind("echo"))
	if err == nil {
		t.Fatal("kind=echo 未注册却启动了")
	}
	if defaultRan != "" {
		t.Fatal("未注册的 kind 不得退回默认实现")
	}
}

func TestRun_空kind用默认实现(t *testing.T) {
	reset()
	if err := server.Run(context.Background(), server.Config{}, http.NewServeMux(), server.WithKind("")); err != nil {
		t.Fatal(err)
	}
	if defaultRan == "" {
		t.Fatal("空 kind 应使用默认实现")
	}
}

func TestRun_已注册的kind被选中(t *testing.T) {
	reset()
	if err := server.Run(context.Background(), server.Config{}, http.NewServeMux(), server.WithKind("fake-alt")); err != nil {
		t.Fatal(err)
	}
	if altRan == "" || defaultRan != "" {
		t.Fatalf("应只启动 fake-alt, 实际 default=%q alt=%q", defaultRan, altRan)
	}
}
