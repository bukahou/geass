package service

import (
	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/user/model"
)

// AccessClaimsFor 拼一张 access token 的内容 —— 本服务里只有这一处。
//
// 登录、续期、改密 / 改邮箱后给当前设备重签, 签出的令牌由网关同一个中间件读; 各拼各的话, 少放一项
// 只会在其中一条路径上出错 (比如少了会话 id, 「登出其它设备」就只在改完密码之后用不了)。
//
// ⛔ 不放权限: 权限进了令牌, 改权限就必须同时吊销这个用户的全部会话, 否则要等令牌过期才生效。
func AccessClaimsFor(user *model.User, sessionID string) *authv1.AccessClaims {
	claims := &authv1.AccessClaims{Username: user.Username, SessionId: sessionID}
	if !user.ID.IsZero() { // 全零 id = 没有用户: 留空, 签发时会被拒绝
		claims.UserId = user.ID.String()
	}
	return claims
}
