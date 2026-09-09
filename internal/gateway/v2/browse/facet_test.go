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
