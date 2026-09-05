// Package api 实现 user.v1 的 2 个 Connect handler (AuthService + UserService)。
package api

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/bukahou/geass-v3/pkg/binuuid"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名 (跟 history/favorite 一致)。
const MetadataKeyUserID = "x-user-id"

// extractUserID 从 Connect 请求 header 取 x-user-id。
// 未登录场景 (Login / Register / ForgotPassword / ResetPassword) 不调此函数。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New("缺少 "+MetadataKeyUserID+" header"))
	}

	// ⚠️ 值是 UUID 的字符串形式 —— 存储层的 BINARY(16) 不外泄到服务间契约。
	userID, err := binuuid.Parse(raw)
	if err != nil {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			fmt.Errorf("%s 不是合法 UUID: %s", MetadataKeyUserID, raw))
	}
	// ⛔ 零值 UUID 不属于任何人 —— 与 binuuid.Value 拒绝写入零值同一条理由。
	if userID.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New(MetadataKeyUserID+" 是零值 UUID"))
	}
	return userID, nil
}

func internalErr(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}

func notFound(err error) error {
	return connect.NewError(connect.CodeNotFound, err)
}

func unauthenticated(err error) error {
	return connect.NewError(connect.CodeUnauthenticated, err)
}

func permissionDenied(err error) error {
	return connect.NewError(connect.CodePermissionDenied, err)
}

func alreadyExists(err error) error {
	return connect.NewError(connect.CodeAlreadyExists, err)
}

// MetadataKeySessionID 是 gateway 从 access token 的 sid claim 注入的会话 id。
const MetadataKeySessionID = "X-Session-Id"

// extractSessionID 取当前请求所属的会话 id。
//
// ⚠️ 取不到时返回空串而不是报错 —— 它只用于两处:
//
//	· 会话列表的 isCurrent 标记 (取不到就一条都不标, 界面退化但不出错)
//	· 「登出其它设备」的保留目标 (⭐ 取不到时那个操作【必须拒绝】, 见 service)
//
// ⛔ 两处的处置刻意不同: 前者宽容, 后者严格 ——
// 因为后者取不到就会把用户自己也登出。
func extractSessionID(req connect.AnyRequest) string {
	return req.Header().Get(MetadataKeySessionID)
}
