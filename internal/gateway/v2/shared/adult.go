package shared

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// adultTypes 是需要 content:adult 才可见的类型。
//
// ⭐⭐ 这是【v2 全部成人门禁的唯一判据表】——  browse/library 的分段、
// search 的分组、by-facet 与 detail 的拒绝, 全都读它。
// ⛔ 不要在别处再写一份类型清单: 两份清单必然有一天不一致,
// 而不一致的症状是"某个入口漏了门禁", 且没有任何报错。
//
// ⚠️ 网关配置 GEASS_GATEWAY_REST_ROLE_PREFIXES 里的
// /api/v2/browse/{av,uraanime,threed,clip,voice} 与本表【必须一致】——
// 那是路径前缀那一层的门禁, 覆盖 related 那四个端点。
// ⚠️ 但它【覆盖不到】mediaType 写在查询参数或由 handler 聚合的端点
// (by-facet / detail / library / search) —— 那些只能靠本表。
var adultTypes = map[api.MediaType]bool{
	api.MediaTypeAv: true, api.MediaTypeUraanime: true,
	api.MediaTypeThreed: true, api.MediaTypeClip: true,
	api.MediaTypeVoice: true,
}

// IsAdultType 报告某类型是否属于成人内容。
func IsAdultType(mt api.MediaType) bool { return adultTypes[mt] }

// AdultTypeCount 供测试断言表的规模 —— 新增一项而忘了同步网关配置时,
// 那条测试会失败。
func AdultTypeCount() int { return len(adultTypes) }

// RequireAdult 成人类型的门禁: 无权限时返回 permission_denied。
//
// ⚠️ 错误文案刻意只说"权限不足", ⛔ 不说"这是成人内容" ——
// 后者等于告诉无权者"这个 id 确实存在且是成人内容"。
func RequireAdult(ctx context.Context, mt api.MediaType) error {
	if adultTypes[mt] && !HasPermission(ctx, PermContentAdult) {
		return connect.NewError(connect.CodePermissionDenied, errors.New("权限不足"))
	}
	return nil
}
