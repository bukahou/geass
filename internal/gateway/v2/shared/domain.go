package shared

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ===== 内容领域 (公开 / 私密) =====
//
// ⭐ 2026-10-11 用户裁定: 公开与私密分开; 哪个类型属于哪个领域【只由服务端决定】,
// 判据就是 adultTypes 这一张表 (与 browse / detail / search 同一处)。⭐ 不传 domain = 只有公开。

// allMediaTypes 全部类型 (固定顺序) —— 领域 = 其中 IsAdultType 为真 / 为假的那一半。
var allMediaTypes = []api.MediaType{
	api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum, api.MediaTypeSong,
	api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice,
}

// MeTypeFilter 「我的」系列列表 (历史 / 收藏 / 在追 / 更新) 传给下游的类型过滤:
// 二者只有一个非空 —— Single = 点名查一类; Set = 整个领域 (下游会忽略它不存的类型)。
type MeTypeFilter struct {
	Single string
	Set    []string
}

// ResolveMeDomain 把 (domain, mediaType) 归一成下游的类型过滤。
//
//   - 传了 mediaType 不传 domain: 领域由 mediaType 决定 (点名查 av 就是私密, 意图明确)
//   - 两者都传且矛盾 (domain=public + mediaType=av): 400
//   - 都不传: 只有公开
//   - 落在私密领域而无 content:adult: 403 (在取数之前)
func ResolveMeDomain(ctx context.Context, d *api.ContentDomain, mt *api.MediaType) (MeTypeFilter, error) {
	if mt != nil {
		private := IsAdultType(*mt)
		if d != nil && (*d == api.ContentDomainPrivate) != private {
			return MeTypeFilter{}, BadRequest("mediaType 不属于该领域")
		}
		if err := requireDomain(ctx, private); err != nil {
			return MeTypeFilter{}, err
		}
		single := DownstreamMediaType(*mt)
		if single == "" {
			return MeTypeFilter{}, BadRequest("不支持的 mediaType: " + string(*mt))
		}
		return MeTypeFilter{Single: single}, nil
	}
	private := d != nil && *d == api.ContentDomainPrivate
	if err := requireDomain(ctx, private); err != nil {
		return MeTypeFilter{}, err
	}
	set := make([]string, 0, len(allMediaTypes))
	for _, t := range allMediaTypes {
		if IsAdultType(t) == private {
			if ds := DownstreamMediaType(t); ds != "" {
				set = append(set, ds)
			}
		}
	}
	return MeTypeFilter{Set: set}, nil
}

func requireDomain(ctx context.Context, private bool) error {
	if private && !HasPermission(ctx, PermContentAdult) {
		// ⚠️ 只说"权限不足", ⛔ 不说"这是成人内容" (与 RequireAdult 同一纪律)
		return connect.NewError(connect.CodePermissionDenied, errors.New("权限不足"))
	}
	return nil
}
