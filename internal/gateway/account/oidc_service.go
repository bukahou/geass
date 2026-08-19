// oidc_service.go: 第三方登录 (akasha) 的编排层。
//
// 它站在 pkg/oidcrp 与 user 服务之间, 把"一个已验证的上游身份"翻译成
// "一次 geass 登录"。协议部分归 oidcrp, 账号部分归 user 服务 ——
// 本文件只负责把两者接起来, 不含任何协议逻辑也不碰数据库。
package account

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"connectrpc.com/connect"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
	"github.com/bukahou/geass-v3/pkg/oidcrp"
)

// providerAkasha 写进 identities.provider 的值。
//
// 它参与唯一索引 —— 改它等于把所有已建立的身份关联作废
// (老用户下次登录会被当成新人, 建出第二个账号)。
const providerAkasha = "akasha"

// OIDCService 第三方登录的编排。
type OIDCService struct {
	user   *client.UserClients
	logger *slog.Logger
}

func NewOIDCService(user *client.UserClients, logger *slog.Logger) *OIDCService {
	if logger == nil {
		logger = slog.Default()
	}
	return &OIDCService{user: user, logger: logger}
}

// Exchange 用已验证的上游身份换取 geass 自己的 token。
//
// # 这就是"换票"那一下
//
// akasha 的 id_token 到此为止 —— 它只用来证明"这个人是谁", 证明完就丢弃。
// 之后用户手上拿的、网关认的, 全是 geass 自己签的 token。akasha 不可用时
// 已登录用户完全无感。
func (s *OIDCService) Exchange(ctx context.Context, r *http.Request, id oidcrp.Identity) (*userv1.LoginResponse, error) {
	resp, err := s.user.Auth.LoginWithIdentity(ctx, connect.NewRequest(&userv1.LoginWithIdentityRequest{
		Provider: providerAkasha,
		Subject:  id.Subject,
		// ⚠️ 这些【只是上游的说法】。user 服务会把 Email 写进 upstream_email
		// 而非 email —— 后者是"用户向 geass 证明过的", 是找回密码的依据。
		Email:             id.Email,
		Name:              id.Name,
		PreferredUsername: id.PreferredUsername,
		AvatarUrl:         id.Picture,

		ClientIp:   clientIP(r),
		DeviceInfo: r.UserAgent(),
		UserAgent:  r.UserAgent(),
	}))
	if err != nil {
		return nil, fmt.Errorf("第三方身份换票失败: %w", err)
	}
	return resp.Msg, nil
}

// clientIP 取真实客户端 IP。
//
// 生产在 cloudflared → Gateway API 之后, RemoteAddr 永远是上一跳的地址,
// 只有 X-Forwarded-For 才有真实来源。取【第一段】: 后面的是各级代理自己追加的。
//
// ⚠️ 这个值只进登录历史, 不参与任何安全判断 —— XFF 是客户端可伪造的头,
// 拿它做限流或封禁会被轻易绕过。
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
