// Package api 实现 user.v1 的 2 个 Connect handler (AuthService + UserService)。
package api

import (
	"context"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/identity"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名 (跟 history/favorite 一致)。
const MetadataKeyUserID = identity.HeaderUserID

// extractUserID 取网关注入的调用者 id (解析规则见 pkg/identity)。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	return identity.UserIDFromHeader(req.Header())
}

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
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
const MetadataKeySessionID = identity.HeaderSessionID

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
