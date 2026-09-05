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
