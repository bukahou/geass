package api

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/bukahou/gokit/localauth"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/service"
)

type capturePasswordChange struct {
	service.UserService
	got service.PasswordChangeInput
}

func (c *capturePasswordChange) UpdatePassword(_ context.Context, in service.PasswordChangeInput) (localauth.ChangeOutcome, error) {
	c.got = in
	return localauth.ChangeOutcome{}, nil
}

// 改密重签当前设备的会话时, 来源 IP 与设备名取网关在请求体里转交的值,
// ⛔ 不取服务间请求头 (那里的 User-Agent 是网关自己的 RPC 客户端, 且没有 X-Client-Ip)。
func TestUpdatePassword_来源取请求体转交的值(t *testing.T) {
	svc := &capturePasswordChange{}
	api := NewUserAPI(svc)
	req := connect.NewRequest(&userv1.UpdatePasswordRequest{
		OldPassword: "old", NewPassword: "new-password-123",
		ClientIp: "203.0.113.5", UserAgent: "Mozilla/5.0 Chrome",
	})
	req.Header().Set(MetadataKeyUserID, "01a0ffff-0000-7000-8000-00000000f001")
	req.Header().Set("User-Agent", "connect-go/1.19 (go1.26)")
	if _, err := api.UpdatePassword(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if svc.got.DeviceInfo != "Mozilla/5.0 Chrome" || svc.got.ClientIP != "203.0.113.5" {
		t.Fatalf("应取请求体转交的 UA / IP, 实际 DeviceInfo=%q ClientIP=%q", svc.got.DeviceInfo, svc.got.ClientIP)
	}
}
