package shared

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/mediatype"
)

// IsAdultType 报告某类型是不是私密内容 (需要 content:adult 才可见)。登记在 internal/mediatype。
//
// ⭐⭐ 网关全部成人门禁的判据都从这里来 —— browse/library 的分段、search 的分组、by-facet 与 detail 的拒绝、
// /me 与片单 / 追番的写入。
//
// 路径里带着类型的端点 (/api/v2/browse/<类型>/…) 另由网关配置 GEASS_GATEWAY_REST_ROLE_PREFIXES 按前缀拦,
// 有没有拦全在启动时核对 (见 middleware.OpenPrivatePaths)。
func IsAdultType(mt api.MediaType) bool {
	kind, _ := mediatype.FindPublic(string(mt))
	return kind.Private
}

// RequireAdult 成人类型的门禁 (见 RequirePrivate): 没登录 unauthenticated, 登录了但无权限 permission_denied。
func RequireAdult(ctx context.Context, mt api.MediaType) error {
	return RequirePrivate(ctx, IsAdultType(mt))
}

// RequirePrivate 私密内容的门禁 —— handler 内全部私密分支 (成人类型、domain=private) 都经这里, ⛔ 不在各 handler 里另判。
// private 为假时放行。
//
//   - 没登录 (访客) → unauthenticated (401): 与路径前缀那一层 (/browse/av/… 访客 401) 同一口径, 客户端据此引导登录
//   - 登录了但没有 content:adult → permission_denied (403)
//   - 登录了但权限没查成 (user 服务不可用) → unavailable (503): 同样不放行, ⛔ 但不说「权限不足」——
//     那会让有权限的人以为权限被收回了, 而重试一次就好
//
// ⚠️ 错误文案刻意只说"需要登录 / 权限不足", ⛔ 不说"这是成人内容" ——
// 后者等于告诉无权者"这个 id 确实存在且是成人内容"。
func RequirePrivate(ctx context.Context, private bool) error {
	if !private {
		return nil
	}
	has, err := CheckPermission(ctx, PermContentAdult)
	if has {
		return nil
	}
	if err != nil {
		return errPermissionUnknown
	}
	if !IsAuthenticated(ctx) {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("需要登录"))
	}
	return connect.NewError(connect.CodePermissionDenied, errors.New("权限不足"))
}

// errPermissionUnknown 权限没查成 (原因已由 CheckPermission 留痕)。
var errPermissionUnknown = connect.NewError(connect.CodeUnavailable, errors.New("暂时无法确认权限, 请稍后重试"))

// DownstreamTypesWhere 全部类型中满足 keep 的那些, 翻成下游类型名 (固定顺序; 下游不支持的类型跳过)。
func DownstreamTypesWhere(keep func(api.MediaType) bool) []string {
	out := make([]string, 0, len(allMediaTypes))
	for _, t := range allMediaTypes {
		if !keep(t) {
			continue
		}
		if ds := DownstreamMediaType(t); ds != "" {
			out = append(out, ds)
		}
	}
	return out
}
