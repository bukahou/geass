package api

import (
	"strconv"
	"time"

	"github.com/bukahou/gokit/localauth"

	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/model"
)

// ============ User → Proto ============

// userToProto 把用户主体映射到对外视图。
//
// ⚠️ perms 单独传入而【不是】从 model.User 里读 —— model.User 是一行 DB 记录,
// 权限在另一张表。把它塞进 User 结构体会让"这个 User 的权限是不是已加载"
// 变成一个每个调用点都要想的问题, 而忘记加载的表现是【静默降权】。
// 作为参数就没有这个状态: 不传就编译不过。
//
// ⭐ perms 为 nil 时输出空数组而不是 null —— 空集是普通用户的正常状态。
func userToProto(u *model.User, perms []string) *userv1.User {
	if u == nil {
		return nil
	}
	if perms == nil {
		perms = []string{}
	}
	return &userv1.User{
		Id:            u.ID.String(),
		Username:      u.Username,
		Name:          u.DisplayName,
		Email:         u.EmailOrEmpty(),
		AvatarUrl:     u.AvatarURL,
		Status:        u.Status.String(),
		LastLoginAt:   timestampPtrOrNil(u.LastLoginAt),
		EmailVerified: u.EmailVerified,
		Permissions:   perms,
		CreatedAt:     timestampOrNil(u.CreatedAt),
		UpdatedAt:     timestampOrNil(u.UpdatedAt),
		// ⚠️ auth_type 列已不存在 —— 从「有没有口令哈希」推导。
		// 契约保留这个字段是因为管理台要据此决定显不显示密码相关操作,
		// 而那是个真实需求; 变的只是数据源 (一个事实一个来源)。
		AuthType:      authTypeOf(u),
		UpstreamEmail: u.UpstreamEmail,
	}
}

// authTypeOf 由 password_hash 是否为 NULL 推导账号类型。
func authTypeOf(u *model.User) string {
	if u.IsOIDCOnly() {
		return "federated"
	}
	return "password"
}

// usersToProto 批量映射。⚠️ permsOf 按用户 id 取权限, 缺失即空集。
func usersToProto(items []*model.User, permsOf map[string][]string) []*userv1.User {
	result := make([]*userv1.User, len(items))
	for i, u := range items {
		result[i] = userToProto(u, permsOf[u.ID.String()])
	}
	return result
}

// ============ Session → Proto ============

// sessionToProto 把守卫的会话记录映射成对外视图。
//
// ⚠️ currentID 来自 access token 的 sid claim ——
// ⛔ 不由前端猜, 也⛔不要求客户端上传 refresh 明文。
func sessionToProto(r localauth.SessionRecord, currentID string) *userv1.Session {
	id, _ := strconv.ParseInt(r.ID, 10, 64)
	return &userv1.Session{
		Id:           id,
		UserId:       r.UserID,
		DeviceInfo:   r.DeviceInfo,
		IpAddress:    r.ClientIP,
		ExpiresAt:    timestampOrNil(r.ExpiresAt),
		CreatedAt:    timestampOrNil(r.CreatedAt),
		LastActiveAt: timestampOrNil(r.LastActiveAt),
		IsValid:      true,
		// ⭐ 没有它, 用户点「登出其它设备」会连自己一起登出。
		IsCurrent: r.ID != "" && r.ID == currentID,
	}
}

func sessionsToProto(items []localauth.SessionRecord, currentID string) []*userv1.Session {
	result := make([]*userv1.Session, len(items))
	for i, r := range items {
		result[i] = sessionToProto(r, currentID)
	}
	return result
}

// ============ 工具 ============

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

// timestampPtrOrNil 处理 *time.Time (nullable DB 列)。
func timestampPtrOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(*t)
}
