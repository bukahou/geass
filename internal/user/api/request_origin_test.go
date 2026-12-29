package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/binuuid"
)

var errStop = errors.New("看到来源就够了")

// originSpy 每个方法都只记下请求的来源。
type originSpy struct {
	service.AuthService
	service.UserService
	seen service.RequestOrigin
}

func (s *originSpy) note(ctx context.Context) error {
	s.seen = service.RequestOriginFrom(ctx)
	return errStop
}

func (s *originSpy) Login(ctx context.Context, _ service.LoginInput) (*service.LoginResult, error) {
	return nil, s.note(ctx)
}
func (s *originSpy) SendRegisterCode(ctx context.Context, _, _ string) error { return s.note(ctx) }
func (s *originSpy) Register(ctx context.Context, _ service.RegisterInput) (*service.Registered, error) {
	return nil, s.note(ctx)
}
func (s *originSpy) SetupPassword(ctx context.Context, _ service.PasswordSetupInput) (service.PasswordSet, error) {
	return service.PasswordSet{}, s.note(ctx)
}
func (s *originSpy) ForgotPassword(ctx context.Context, _ string, _ localaccount.DeviceCredentials) error {
	return s.note(ctx)
}
func (s *originSpy) ResetPassword(ctx context.Context, _ service.PasswordResetInput) (service.PasswordSet, error) {
	return service.PasswordSet{}, s.note(ctx)
}
func (s *originSpy) Reauthenticate(ctx context.Context, _ service.ReauthInput) (time.Time, error) {
	return time.Time{}, s.note(ctx)
}
func (s *originSpy) RequestEmailChange(ctx context.Context, _ binuuid.ID, _, _ string) error {
	return s.note(ctx)
}
func (s *originSpy) RequestPasswordChange(ctx context.Context, _ binuuid.ID, _ localaccount.DeviceCredentials) error {
	return s.note(ctx)
}

func (s *originSpy) ChangePassword(ctx context.Context, _ service.PasswordChangeInput) (service.PasswordChanged, error) {
	return service.PasswordChanged{}, s.note(ctx)
}
func (s *originSpy) ConfirmEmailChange(ctx context.Context, _ binuuid.ID, _, _ string) (service.EmailChange, error) {
	return service.EmailChange{}, s.note(ctx)
}

const (
	browserIP = "203.0.113.5"
	browserUA = "Mozilla/5.0 Chrome"
	browserL  = "ja,en;q=0.8"
)

// fromGateway 网关发来的请求: 服务间请求头里的 User-Agent 与来源都是网关自己的, 用户的在请求体里。
func fromGateway[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set(MetadataKeyUserID, "01a0ffff-0000-7000-8000-00000000f001")
	req.Header().Set("User-Agent", "connect-go/1.19 (go1.26)")
	req.Header().Set("X-Forwarded-For", "10.0.0.9")
	req.Header().Set("Accept-Language", "de")
	return req
}

// 每个要按来源限次数、要写信、要建会话的方法, 都取请求体里转交的来源地址、语言与设备。
// 漏传来源地址不会报错: 按来源的锁定悄悄失效。
func TestRequestOrigin_取请求体转交的(t *testing.T) {
	spy := &originSpy{}
	auth, user, ctx := NewAuthAPI(spy), NewUserAPI(spy, nil, nil), context.Background()
	onlySource := service.RequestOrigin{Address: browserIP}
	mails := service.RequestOrigin{Address: browserIP, AcceptLanguage: browserL}
	device := service.RequestOrigin{Address: browserIP, UserAgent: browserUA}
	both := service.RequestOrigin{Address: browserIP, UserAgent: browserUA, AcceptLanguage: browserL}
	for name, tc := range map[string]struct {
		call func()
		want service.RequestOrigin
	}{
		"登录": {func() {
			_, _ = auth.Login(ctx, fromGateway(&userv1.LoginRequest{ClientIp: browserIP, UserAgent: browserUA}))
		}, device},
		"注册发码": {func() {
			_, _ = auth.SendRegisterCode(ctx, fromGateway(&userv1.SendRegisterCodeRequest{ClientIp: browserIP, AcceptLanguage: browserL}))
		}, mails},
		"注册": {func() {
			_, _ = auth.Register(ctx, fromGateway(&userv1.RegisterRequest{ClientIp: browserIP, UserAgent: browserUA}))
		}, device},
		"凭设定码设口令": {func() {
			_, _ = auth.SetupPassword(ctx, fromGateway(&userv1.SetupPasswordRequest{ClientIp: browserIP, UserAgent: browserUA, AcceptLanguage: browserL}))
		}, both},
		"近期认证": {func() {
			_, _ = user.Reauthenticate(ctx, fromGateway(&userv1.ReauthenticateRequest{ClientIp: browserIP}))
		}, onlySource},
		"申请找回": {func() {
			_, _ = user.ForgotPassword(ctx, fromGateway(&userv1.ForgotPasswordRequest{ClientIp: browserIP, AcceptLanguage: browserL}))
		}, mails},
		"重设": {func() {
			_, _ = user.ResetPassword(ctx, fromGateway(&userv1.ResetPasswordRequest{ClientIp: browserIP, UserAgent: browserUA, AcceptLanguage: browserL}))
		}, both},
		"改密发码": {func() {
			_, _ = user.RequestPasswordChange(ctx, fromGateway(&userv1.RequestPasswordChangeRequest{ClientIp: browserIP, AcceptLanguage: browserL}))
		}, mails},
		"改密": {func() {
			_, _ = user.UpdatePassword(ctx, fromGateway(&userv1.UpdatePasswordRequest{ClientIp: browserIP, AcceptLanguage: browserL}))
		}, mails},
		"改邮箱发码": {func() {
			_, _ = user.RequestEmailChange(ctx, fromGateway(&userv1.RequestEmailChangeRequest{ClientIp: browserIP, AcceptLanguage: browserL}))
		}, mails},
		"改邮箱": {func() {
			_, _ = user.ConfirmEmailChange(ctx, fromGateway(&userv1.ConfirmEmailChangeRequest{ClientIp: browserIP, UserAgent: browserUA, AcceptLanguage: browserL}))
		}, both},
	} {
		spy.seen = service.RequestOrigin{}
		if tc.call(); spy.seen != tc.want {
			t.Errorf("%s: 来源是 %+v, 期望 %+v", name, spy.seen, tc.want)
		}
	}
}
