// Package api 实现 user.v1 的 2 个 Connect handler (AuthService + UserService)。
package api

import (
	"errors"
	"fmt"
	"strconv"

	"connectrpc.com/connect"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名 (跟 history/favorite 一致)。
const MetadataKeyUserID = "x-user-id"

// extractUserID 从 Connect 请求 header 取 x-user-id。
// 未登录场景 (Login / Register / ForgotPassword / ResetPassword) 不调此函数。
func extractUserID(req connect.AnyRequest) (int64, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return 0, connect.NewError(connect.CodeUnauthenticated, errors.New("缺少 "+MetadataKeyUserID+" header"))
	}

	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, connect.NewError(connect.CodeUnauthenticated, fmt.Errorf("%s 不是合法整数: %s", MetadataKeyUserID, raw))
	}
	if userID <= 0 {
		return 0, connect.NewError(connect.CodeUnauthenticated, fmt.Errorf("%s 必须为正整数", MetadataKeyUserID))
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
