package account

import (
	"context"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/bukahou/akasha/pkg/oidcrp"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
)

// captureAuth 记下换票请求里的来源 IP。
type captureAuth struct {
	userv1connect.AuthServiceClient
	got *userv1.LoginWithIdentityRequest
}

func (c *captureAuth) LoginWithIdentity(
	_ context.Context, req *connect.Request[userv1.LoginWithIdentityRequest],
) (*connect.Response[userv1.LoginResponse], error) {
	c.got = req.Msg
	return connect.NewResponse(&userv1.LoginResponse{}), nil
}

// 第三方登录记的来源 IP 与密码登录同一来源 (CF-Connecting-IP); 客户端可写的 X-Forwarded-For 不进登录历史。
func TestExchange_来源IP只认Cloudflare(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{"CF 头与伪造的 XFF 同在", map[string]string{"CF-Connecting-IP": "203.0.113.7", "X-Forwarded-For": "198.51.100.9"}, "203.0.113.7"},
		{"只有伪造的 XFF", map[string]string{"X-Forwarded-For": "198.51.100.9"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			auth := &captureAuth{}
			r := httptest.NewRequest("GET", "/api/auth/oidc/callback", nil)
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			svc := NewOIDCService(&client.UserClients{Auth: auth})
			if _, err := svc.Exchange(context.Background(), r, oidcrp.Identity{Subject: "sub-1"}); err != nil {
				t.Fatal(err)
			}
			if auth.got.GetClientIp() != tc.want {
				t.Fatalf("ClientIp = %q, 期望 %q", auth.got.GetClientIp(), tc.want)
			}
		})
	}
}
