package shared

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/bukahou/geass/pkg/identity"
)

// 权限判定。
//
// ⛔ v2 【不定义任何新权限】, 也不做任何认证 —— 权限模型在 user 服务的
// user_permissions 表, 与 v1 完全同一套。本文件只负责【取到】它。
//
// ⭐ 与共享模块 gokit/localauth 的边界: 登录 / 会话 / 口令 / 验证码 / 吊销纪元
// 全在 gokit 里; 权限【不在】(权限不进 JWT)。v2 对两边都不改。
//
// # ⚠️⚠️ 为什么这里要能【自己查】, 而不是只读网关注入的头
//
// 网关的 rest_auth 只在【命中受限前缀】时才查权限并注入 X-User-Permissions
// (热路径不付这次调用的成本, 见 rest_auth.go 第 4 步)。v2 有三个端点
// 不在受限前缀里, 却必须知道调用者有没有 content:adult:
//
//	/api/v2/browse/library   按权限决定出几段 (无权者整段不返回)
//	/api/v2/search           按权限决定出几组
//	/api/v2/browse/by-facet  成人类型写在【查询参数】里, 前缀门禁够不着它
//
// ⛔ 只读头的话, 这三处对【有权限的登录用户】也会判成"无权" ——
// 症状是"我明明有权限却看不到私密空间", 而且没有任何错误。
// ⇒ 头有就用头 (受限前缀上网关已经查过, 不重复调), 没有就自己查一次。
//
// ⭐ 惰性: 只有真正调用 HasPermission 的请求才会触发那次查询。
// 八个 related 端点、动漫季度端点都不问权限, 因此不付成本。

// 权限字符串 —— 与 internal/user/model/permission.go 保持一致。
// ⚠️ 这里重复声明是因为 gateway 不得 import user 的 internal 包 (依赖方向单向);
// ⛔ 值改了两处都要改, 而漏改的症状是"门禁静默失效"。
const (
	PermContentAdult = "content:adult"
	PermUserManage   = "user:manage"
	PermAll          = "*"
)

// PermissionSource 查用户权限。由 internal/gateway/client.PermissionClient 满足。
//
// ⚠️ 这里【重新声明】而不是 import client 包: shared 是最底层, 反向依赖会成环。
type PermissionSource interface {
	GetPermissions(ctx context.Context, userID string) (perms []string, active bool, err error)
}

// permKey 是 ctx 里存权限解析器的键。
type permKey struct{}

// permResolver 惰性求值一次, 结果在本请求内复用。
type permResolver struct {
	once   sync.Once
	set    map[string]struct{}
	err    error            // 查权限【调用失败】(⛔ 与「查到了, 没有权限」是两件事)
	header string           // 网关已注入的权限头 (受限前缀上非空)
	userID string           // 登录用户; 空 = 匿名
	src    PermissionSource // 可为 nil (单元测试 / 未装配)
}

func (r *permResolver) resolve(ctx context.Context) map[string]struct{} {
	r.once.Do(func() {
		if r.header != "" {
			r.set = parsePermList(r.header)
			return
		}
		if r.userID == "" || r.src == nil {
			return
		}
		perms, active, err := r.src.GetPermissions(ctx, r.userID)
		if err != nil {
			// ⛔ 查不成 → 不放行 (fail-closed), 但留住错误: 门禁据此答「现在确认不了」而不是「你没有权限」。
			LogDegraded(ctx, "permission", err)
			r.err = err
			return
		}
		if !active {
			return // 账号不可用 → 没有任何权限
		}
		r.set = parsePermList(strings.Join(perms, ","))
	})
	return r.set
}

func parsePermList(raw string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			set[p] = struct{}{}
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

// WithPermissions 把权限解析器装进 ctx。由 v2 的 forwardMetadata 中间件调用。
//
// ⚠️ 此刻【不】发起任何查询 —— 见文件头的"惰性"。
func WithPermissions(ctx context.Context, h http.Header, src PermissionSource) context.Context {
	return context.WithValue(ctx, permKey{}, &permResolver{
		header: h.Get("X-User-Permissions"),
		userID: h.Get(identity.HeaderUserID),
		src:    src,
	})
}

// WithPermissionSet 一个【已登录】、权限恰为 perms 的调用者 (单元测试用; 不给 perms = 登录了但没有任何权限)。
// 访客用 WithPermissions(ctx, http.Header{}, nil) —— 与线上同一条装配路径。
func WithPermissionSet(ctx context.Context, perms ...string) context.Context {
	return context.WithValue(ctx, permKey{}, &permResolver{header: strings.Join(perms, ","), userID: "test-user"})
}

// IsAuthenticated 报告当前调用者是否已登录 (网关验签后注入了 X-User-Id)。
//
// ⭐ 判据与权限解析同一个来源 (WithPermissions 读到的身份头), ⛔ 不另读一次头:
// 可选登录路径上没带 token 的访客, 身份头在网关第 0 步已被剥离, 这里看到的就是空。
// 没装解析器 (未经 forwardMetadata) 也按未登录算。
func IsAuthenticated(ctx context.Context) bool {
	r, ok := ctx.Value(permKey{}).(*permResolver)
	return ok && r.userID != ""
}

// HasPermission 报告当前调用者是否具备某权限。查不成时为 false (已留痕) ——
// 只用于「多显示一部分内容」; 要对外答「没有权限」的地方用 CheckPermission。
func HasPermission(ctx context.Context, perm string) bool {
	has, _ := CheckPermission(ctx, perm)
	return has
}

// CheckPermission 当前调用者是否具备某权限; err != nil = 没查成, 不知道有没有 (此时 has 恒为 false)。
//
// ⛔ 只支持【精确匹配】与单个 "*", 不做 "content:*" 这类部分通配 ——
// 与 user/model.Set.Has 同一条规则。理由:
// 匹配器是安全 bug 的产地, 而精确匹配的正确性不依赖任何解析。
func CheckPermission(ctx context.Context, perm string) (has bool, err error) {
	r, ok := ctx.Value(permKey{}).(*permResolver)
	if !ok {
		return false, nil
	}
	set := r.resolve(ctx)
	if r.err != nil {
		return false, r.err
	}
	if _, ok := set[PermAll]; ok {
		return true, nil
	}
	_, ok = set[perm]
	return ok, nil
}
