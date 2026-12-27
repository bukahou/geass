package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/shared"
	"github.com/bukahou/geass/pkg/clientsource"
)

// 登录的处理函数从 ctx 里取三样: 验签注入的用户、来源 IP (登录防护)、User-Agent (登录设备的名字)。
func TestForwardMetadata_身份与来源都放进ctx(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/auth/sessions", nil)
	r.Header.Set("X-User-Id", "01a0ffff-0000-7000-8000-00000000f001")
	r.Header.Set("CF-Connecting-IP", "203.0.113.7")
	r.Header.Set("User-Agent", "geass-test/1")
	var got [3]string
	handler := forwardMetadata(func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, _ any) (any, error) {
		got = [3]string{client.ForwardedUserID(ctx), clientsource.AddressFrom(ctx), shared.UserAgentFrom(ctx)}
		return nil, nil
	}, "ListSessions")
	if _, err := handler(context.Background(), httptest.NewRecorder(), r, nil); err != nil {
		t.Fatal(err)
	}
	if want := [3]string{"01a0ffff-0000-7000-8000-00000000f001", "203.0.113.7", "geass-test/1"}; got != want {
		t.Errorf("实际 %q, 应为 %q", got, want)
	}
}
