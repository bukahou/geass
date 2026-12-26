package shared

import (
	"context"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/mediatype"
)

// ===== 内容领域 (公开 / 私密) =====
//
// ⭐ 2026-10-11 用户裁定: 公开与私密分开; 哪个类型属于哪个领域【只由服务端决定】,
// 判据是 IsAdultType (与 browse / detail / search 同一处)。⭐ 不传 domain = 只有公开。

// allMediaTypes 全部类型 (固定顺序) —— 领域 = 其中 IsAdultType 为真 / 为假的那一半。
var allMediaTypes = func() []api.MediaType {
	kinds := mediatype.All()
	out := make([]api.MediaType, len(kinds))
	for i, k := range kinds {
		out[i] = api.MediaType(k.PublicName)
	}
	return out
}()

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
//   - 落在私密领域而无 content:adult: 访客 401 / 登录用户 403 (在取数之前, 见 RequirePrivate)
func ResolveMeDomain(ctx context.Context, d *api.ContentDomain, mt *api.MediaType) (MeTypeFilter, error) {
	if mt != nil {
		private := IsAdultType(*mt)
		if d != nil && (*d == api.ContentDomainPrivate) != private {
			return MeTypeFilter{}, BadRequest("mediaType 不属于该领域")
		}
		if err := RequirePrivate(ctx, private); err != nil {
			return MeTypeFilter{}, err
		}
		single := DownstreamMediaType(*mt)
		if single == "" {
			return MeTypeFilter{}, BadRequest("不支持的 mediaType: " + string(*mt))
		}
		return MeTypeFilter{Single: single}, nil
	}
	private := d != nil && *d == api.ContentDomainPrivate
	if err := RequirePrivate(ctx, private); err != nil {
		return MeTypeFilter{}, err
	}
	return MeTypeFilter{Set: domainTypes(private)}, nil
}

// DomainOf 这一类属于哪个领域 (判据同上, 只有 IsAdultType)。
func DomainOf(mt api.MediaType) api.ContentDomain {
	if IsAdultType(mt) {
		return api.ContentDomainPrivate
	}
	return api.ContentDomainPublic
}

// domainTypes 一个领域 (公开 / 私密) 里的全部类型, 下游写法, 顺序固定。
func domainTypes(private bool) []string {
	set := make([]string, 0, len(allMediaTypes))
	for _, t := range allMediaTypes {
		if IsAdultType(t) == private {
			if ds := DownstreamMediaType(t); ds != "" {
				set = append(set, ds)
			}
		}
	}
	return set
}

// CollectionTypes 片单算哪些类型的成员: 只算公开作品 (下游写法)。
// ⭐ 片单的列表 / 详情 / 归属查询, 以及作品页给不给「加入片单」都从这里取, 「片单只展示公开作品」只有这一处表达。
func CollectionTypes() []string { return domainTypes(false) }
