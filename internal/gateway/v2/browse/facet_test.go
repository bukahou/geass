package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⭐ 这一组守的是网关前缀门禁【够不着】的那个洞:
// /api/v2/browse/by-facet 把 mediaType 写在查询参数里, 路径与非成人请求完全相同,
// 所以 REST_ROLE_PREFIXES 挡不住它 —— 门禁只能在 handler 里。
//
// ⚠️ 用例刻意选【该类型不支持的 field】(av+country / anime+actress):
// 这样调用不会走到下游, 断言仍能区分"被门禁拦住"(permission_denied)
// 与"通过门禁后因参数不支持而拒绝"(invalid_argument)。
// ⛔ 若两种情况返回同一个码, 这个测试就等于没断言。
func code(t *testing.T, err error) connect.Code {
	t.Helper()
	if err == nil {
		t.Fatal("期望返回错误, 实际为 nil")
	}
	return connect.CodeOf(err)
}

func facetReq(mt api.MediaType, f api.FacetField) api.BrowseByFacetRequestObject {
	return api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
		MediaType: mt, Field: f, Value: "x",
	}}
}

func Test门禁_无权者取成人维度被拒(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	} {
		ctx := shared.WithPermissionSet(context.Background()) // 登录但无 content:adult
		_, err := h.BrowseByFacet(ctx, facetReq(mt, api.FacetFieldTag))
		if got := code(t, err); got != connect.CodePermissionDenied {
			t.Fatalf("%s: 期望 permission_denied, 实际 %s", mt, got)
		}
	}
}

// 阳性对照 ①: 有权限时【不是】被门禁拦下 ——
// 换成该类型不支持的 field, 错误码必须是 invalid_argument。
func Test门禁_有权者可通过(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	_, err := h.BrowseByFacet(ctx, facetReq(api.MediaTypeAv, api.FacetFieldCountry))
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("有 content:adult 时不该被门禁拦下, 实际 %s", got)
	}
}

// 阳性对照 ②: 非成人类型不受门禁影响 —— 无权限也应走到参数校验。
func Test门禁_非成人类型不受影响(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background())
	_, err := h.BrowseByFacet(ctx, facetReq(api.MediaTypeAnime, api.FacetFieldActress))
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("anime 不该被成人门禁拦下, 实际 %s", got)
	}
}

// ⚠️ adultTypes 是 library / search / by-facet 三处的共同依据, 也与网关
// REST_ROLE_PREFIXES 一一对应。少一个 = 那个类型的内容对所有登录用户可见。
func Test门禁_成人类型清单不缺项(t *testing.T) {
	want := []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	}
	for _, mt := range want {
		if !shared.IsAdultType(mt) {
			t.Fatalf("%s 应在 adultTypes 里 (同时要在网关 REST_ROLE_PREFIXES 里)", mt)
		}
	}
	if shared.AdultTypeCount() != len(want) {
		t.Fatalf("adultTypes 有 %d 项, 期望 %d —— 新增项必须同步网关配置", shared.AdultTypeCount(), len(want))
	}
	// 对照: 非成人类型不得混进来。
	for _, mt := range []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
	} {
		if shared.IsAdultType(mt) {
			t.Fatalf("%s 被误标为成人类型, 会让正常内容对无权用户消失", mt)
		}
	}
}

// ⭐ 片库目录第一行要显示「5 部在追 · 更新 2」。
// ⛔ 取不到时必须【省略】这两个字段而不是发 0 —— 0 会被客户端显示成
// "你一部都没在追", 那是【错误信息】而不是缺失; 未登录与"没追过"在 UI 上是两回事。
func Test片库目录_追番数取不到时省略而非零(t *testing.T) {
	h := &Handler{} // lib 为 nil ⇒ 问不出来
	follows, updates := h.followCounts(context.Background())
	if follows != nil || updates != nil {
		t.Fatalf("问不出来时应返回 nil (调用方据此省略字段), 实际 %v / %v", follows, updates)
	}
}

// ⭐ 推荐维度的取舍【依据实测分布】, ⛔ 不依据"字段存不存在"或"端点有没有"。
// 这条测试把两端的判据都钉住 —— 两种失败都不构成"相关":
//
//	· 平均取值下作品太少 (动漫同导演 1.2 部/人) ⇒ 点进去只有自己
//	· 一个取值覆盖整个分类 (短剧 actors 全 50 部同一人) ⇒ 什么都给等于什么都没说
func Test推荐维度_byFacet支持季度(t *testing.T) {
	h := &Handler{} // media 为 nil
	ctx := shared.WithPermissionSet(context.Background())

	// ⭐ 判据: 受支持的组合会【走到取数】(media 为 nil ⇒ panic),
	// 不受支持的组合在路由表末尾返回 invalid_argument。
	// ⚠️ 用 panic 当信号看着别扭, 但它恰恰证明了"这条组合确实有下游路径" ——
	// ⛔ 换成"没报 400 就算通过"的话, 路由表少一条时测试仍会绿。
	supported := func(mt api.MediaType, f api.FacetField) (reached bool) {
		defer func() { reached = recover() != nil }()
		_, err := h.fetchFacet(ctx, mt, f, "2026夏", 1, 10)
		_ = err
		return false
	}

	if !supported(api.MediaTypeAnime, api.FacetFieldSeason) {
		t.Fatal("anime + season 应当是受支持的组合 (它是本类型分布最好的维度)")
	}
	// 对照: 别的类型没有季度 —— 应当落到路由表末尾的 400, ⛔ 而不是也走到取数。
	if supported(api.MediaTypeMovie, api.FacetFieldSeason) {
		t.Fatal("movie 没有季度维度, 不该有下游路径")
	}
	if _, err := h.fetchFacet(ctx, api.MediaTypeMovie, api.FacetFieldSeason, "x", 1, 10); err == nil ||
		connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("movie + season 应报 invalid_argument, 实际 %v", err)
	}
}

// ⛔ 标签清单本身就是信息 ——「库里有哪些题材的 av」不该对无权者可见。
// ⚠️ 与 by-facet 同一处判据表, 而且门禁必须在【取数之前】(media 为 nil 时不 panic 就是证据)。
func Test标签清单_成人类型需要权限(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip,
	} {
		ctx := shared.WithPermissionSet(context.Background())
		_, err := h.ListMediaTags(ctx, api.ListMediaTagsRequestObject{MediaType: mt})
		if got := code(t, err); got != connect.CodePermissionDenied {
			t.Fatalf("%s: 期望 permission_denied, 实际 %s", mt, got)
		}
	}
}

// ⚠️ album / track 没有标签表 —— 返回 400 而不是空列表。
// ⛔ 空列表会让客户端以为"这个类型确实没有标签", 而实际是它根本没有这个维度,
// 于是片库那一页会安静地空着而不是报错。
func Test标签清单_无标签维度的类型报400(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background())
	_, err := h.fetchTagCounts(ctx, api.MediaTypeAlbum, 10)
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("album 没有标签表, 期望 invalid_argument, 实际 %s", got)
	}
}
