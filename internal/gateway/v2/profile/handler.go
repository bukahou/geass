// Package profile 实现 API v2 的账号层 —— "我是谁" (handler.go), 与账号与安全 (security.go)。
//
// ⭐ 为什么单独成包而不放进 me: me 包的定位是【我与内容的关系】(历史 / 收藏 /
// 今天一部), 全部落在 history / favorite 两个下游上。账号身份是另一个下游 (user),
// 塞进 me 会让那个包同时依赖三个下游、讲两件事。
//
// ⚠️ 本包【不做】任何认证: 调用者身份由网关 rest_auth 验签后注入 header,
// 再由 client.WithForwardedMetadata 透传给下游 user 服务, 下游按 metadata 里的
// user_id 返回"这个人自己"。⛔ 这里不读 user_id —— 在网关再判一次只会多出
// 一个可能与下游不一致的地方。
package profile

import (
	"context"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"google.golang.org/protobuf/types/known/timestamppb"

	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
)

// Handler 实现 v2 StrictServerInterface 的账号子集。
//
// ⭐ 字段是 Connect 生成的【接口】, 单测直接塞假实现, ⛔ 不必起 user 服务。
type Handler struct {
	user userv1connect.UserServiceClient
}

// NewHandler 构造账号 handler。
func NewHandler(user userv1connect.UserServiceClient) *Handler {
	return &Handler{user: user}
}

// GetMyProfile GET /api/v2/me/profile —— 当前登录用户的资料。
//
// ⭐ 第三方登录回调的唯一依赖: 回调从 URL fragment 拿到 token, 响应里没有用户。
func (h *Handler) GetMyProfile(ctx context.Context, _ api.GetMyProfileRequestObject) (api.GetMyProfileResponseObject, error) {
	resp, err := h.user.GetInfo(ctx, client.NewMediaRequest(ctx, &userv1.GetInfoRequest{}))
	if err != nil {
		return nil, err
	}
	return api.GetMyProfile200JSONResponse(toAuthUser(resp.Msg.GetUser())), nil
}

// toAuthUser 下游 User → v2 AuthUser。
//
// ⚠️ 与登录 (internal/gateway/account) 的 toAuthUserDTO 同一套规则, 但【目标类型不同】(两份契约各生成一份
// AuthUser), 所以是两个函数。
func toAuthUser(u *userv1.User) api.AuthUser {
	if u == nil {
		return api.AuthUser{Permissions: []string{}}
	}
	return api.AuthUser{
		// ⚠️ 下游是 UUID 字符串; 解析失败给零值而不是报错 —— 这是展示用的映射,
		// 不做认证决策, 让整个响应因一个畸形 id 而失败得不偿失。
		Id:       parseUUID(u.GetId()),
		Username: u.GetUsername(),
		// ⭐ 空数组是正常状态 (新注册与 akasha 首登都是零权限)。
		// ⚠️ protojson 会省略空的 repeated 字段, Go 侧拿到 nil, 序列化成 JSON 就是 null ——
		//   而契约里 permissions 是 required, 客户端解码会失败。
		Permissions:   emptyIfNil(u.GetPermissions()),
		Name:          ptr(u.GetName()),
		Email:         ptr(u.GetEmail()),
		AvatarUrl:     ptr(u.GetAvatarUrl()),
		Status:        ptr(u.GetStatus()),
		EmailVerified: ptr(u.GetEmailVerified()),
		CreatedAt:     timePtr(u.GetCreatedAt()),
		AuthType:      authTypeOf(u.GetAuthType()),
	}
}

func ptr[T any](v T) *T { return &v }

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func parseUUID(s string) openapi_types.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		return openapi_types.UUID{}
	}
	return u
}

func emptyIfNil(perms []string) []string {
	if perms == nil {
		return []string{}
	}
	return perms
}

// authTypeOf 不认识的不给: 页面分不清是哪种账号时, 宁可先不显示「账号与安全」。
func authTypeOf(v string) *api.AuthType {
	if t := api.AuthType(v); t.Valid() {
		return &t
	}
	return nil
}
