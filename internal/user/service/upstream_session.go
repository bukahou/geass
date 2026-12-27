package service

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"

	"github.com/bukahou/geass/internal/user/repository"
)

// UpstreamSessionInput 身份内核核对完一次上游登录之后, 建会话要的东西。
type UpstreamSessionInput struct {
	// UserID 内核找到或刚建好的账号
	UserID string
	// Upstream 上游名; AuthenticatedAt 内核核对完回调的时刻。两样都记进会话行
	Upstream        string
	AuthenticatedAt time.Time

	// ClientIP 网关解析好的来源地址; 空串 = 认不出
	ClientIP  string
	UserAgent string
}

// StartUpstreamSession 给经上游登录的账号建会话、签令牌、记登录 —— 与口令登录走同一个出口 (SignIns.Start)。
//
// 身份与账号都已经由内核裁决过; 建会话时重新读一次用户, 读到不能登录的 (恰好在这之间被停用) 返回 ErrUserBanned。
func (s *authService) StartUpstreamSession(ctx context.Context, input UpstreamSessionInput) (*LoginResult, error) {
	ctx = WithRequestOrigin(ctx, RequestOrigin{Address: input.ClientIP, UserAgent: input.UserAgent})
	return s.signIns.Start(ctx, account.UserID(input.UserID), repository.SessionOrigin{
		AuthenticatedAt: input.AuthenticatedAt, Upstream: input.Upstream,
	})
}
