package browse

import (
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== 翻页游标带查询摘要 =====

// queryPage 打一次组合筛选 (anime 走 /browse/anime/query, 其余走 /browse/{mediaType}/query), 返回这一页与错误。
func queryPage(t *testing.T, h *Handler, mt api.MediaType, in api.BrowseQueryInput) (api.MediaCardPage, error) {
	t.Helper()
	if mt == api.MediaTypeAnime {
		resp, err := h.QueryAnimeV2(adultCtx(), api.QueryAnimeV2RequestObject{Body: animeBodyOf(in)})
		if err != nil {
			return api.MediaCardPage{}, err
		}
		return api.MediaCardPage(resp.(api.QueryAnimeV2200JSONResponse)), nil
	}
	resp, err := h.QueryBrowseByType(adultCtx(), api.QueryBrowseByTypeRequestObject{MediaType: mt, Body: &in})
	if err != nil {
		return api.MediaCardPage{}, err
	}
	return api.MediaCardPage(resp.(api.QueryBrowseByType200JSONResponse)), nil
}

// animeBodyOf 同一组字段装进动漫的请求体。
func animeBodyOf(in api.BrowseQueryInput) *api.AnimeQueryV2Input {
	return &api.AnimeQueryV2Input{
		Order: in.Order, TagIds: in.TagIds, NoTags: in.NoTags, Years: in.Years, Decades: in.Decades,
		YearUnknown: in.YearUnknown, Facets: in.Facets, IsCompleted: in.IsCompleted, Limit: in.Limit, Cursor: in.Cursor,
	}
}

// nextOf 取一页 (假下游每页回 2 张, limit=2 时拿满) 并返回它的 nextCursor。
func nextOf(t *testing.T, h *Handler, mt api.MediaType, in api.BrowseQueryInput) *string {
	t.Helper()
	page, err := queryPage(t, h, mt, in)
	if err != nil {
		t.Fatalf("%s %+v: %v", mt, in, err)
	}
	if page.NextCursor == nil {
		t.Fatalf("%s: 拿满一页应有 nextCursor", mt)
	}
	return page.NextCursor
}

// ⭐ 游标只能接着【同一查询】翻: 换类型、换条件、换排序、换 limit 再带旧游标 → 400;
// 同一组条件的不同写法 (tagIds / years 的顺序与重复、facets 的顺序、不给 order 与给默认排序、动漫的 studios 与 facets) 算同一查询。
// 阳性对照: 同条件续翻 200 且送下游第 2 页。
func Test组合筛选_游标带查询摘要(t *testing.T) {
	spy := &filterSpy{}
	h := filterHandler(spy)

	base := api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}}
	cur := nextOf(t, h, api.MediaTypeAv, base)

	// 阳性对照: 同条件续翻
	same := base
	same.Cursor = cur
	if _, err := queryPage(t, h, api.MediaTypeAv, same); err != nil {
		t.Fatalf("同条件续翻应 200, 实际 %v", err)
	}
	if spy.page != 2 || spy.size != 2 {
		t.Fatalf("续翻应取第 2 页 (每页 2), 实际 page=%d size=%d", spy.page, spy.size)
	}

	// 同一查询的不同写法 → 照常翻
	for name, in := range map[string]api.BrowseQueryInput{
		"tagIds 换顺序、带重复":   {Limit: ptr(2), TagIds: &[]int64{1, 3, 1}, Years: &[]int{2024, 2023}},
		"years 换顺序、带重复":    {Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2023, 2024, 2023}},
		"显式给默认排序":          {Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}, Order: ptr(api.BrowseOrderAddedDesc)},
		"noTags=false 与不给": {Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}, NoTags: ptr(false)},
	} {
		in.Cursor = cur
		if _, err := queryPage(t, h, api.MediaTypeAv, in); err != nil {
			t.Errorf("%s: 是同一查询, 应 200, 实际 %v", name, err)
		}
	}

	// 换了查询 → 400
	for name, c := range map[string]struct {
		mt api.MediaType
		in api.BrowseQueryInput
	}{
		"跨类型 (av → uraanime)": {api.MediaTypeUraanime, base},
		"跨类型 (av → anime)":    {api.MediaTypeAnime, base},
		"加了一个年份":              {api.MediaTypeAv, api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023, 2022}}},
		"少了题材":                {api.MediaTypeAv, api.BrowseQueryInput{Limit: ptr(2), Years: &[]int{2024, 2023}}},
		"换了排序":                {api.MediaTypeAv, api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}, Order: ptr(api.BrowseOrderReleaseDesc)}},
		"加了维度":                {api.MediaTypeAv, api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}, Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "S1"}}}},
		"换了 limit (整除)":       {api.MediaTypeAv, api.BrowseQueryInput{Limit: ptr(1), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}}},
		"换了 limit":            {api.MediaTypeAv, api.BrowseQueryInput{Limit: ptr(3), TagIds: &[]int64{3, 1}, Years: &[]int{2024, 2023}}},
	} {
		in := c.in
		in.Cursor = cur
		if _, err := queryPage(t, h, c.mt, in); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}

	// 维度值不同 = 不同查询
	withMaker := api.BrowseQueryInput{Limit: ptr(2), Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "S1"}}}
	makerCur := nextOf(t, h, api.MediaTypeAv, withMaker)
	other := withMaker
	other.Facets = &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "S2"}}
	other.Cursor = makerCur
	if _, err := queryPage(t, h, api.MediaTypeAv, other); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("换了维度值应 400, 实际 %v", err)
	}

	// 多个维度: 换顺序 = 同一查询 (照常翻); 少一个、多一个、换一个值 = 不同查询 (400)
	two := api.BrowseQueryInput{Limit: ptr(2), Facets: &[]api.BrowseFacetFilter{
		{Field: api.FacetFieldActress, Value: "A"}, {Field: api.FacetFieldMaker, Value: "S1"}}}
	twoCur := nextOf(t, h, api.MediaTypeAv, two)
	swapped := api.BrowseQueryInput{Limit: ptr(2), Cursor: twoCur, Facets: &[]api.BrowseFacetFilter{
		{Field: api.FacetFieldMaker, Value: "S1"}, {Field: api.FacetFieldActress, Value: "A"}}}
	if _, err := queryPage(t, h, api.MediaTypeAv, swapped); err != nil {
		t.Errorf("维度换顺序是同一查询, 应 200, 实际 %v", err)
	}
	for name, fs := range map[string][]api.BrowseFacetFilter{
		"少一个维度": {{Field: api.FacetFieldMaker, Value: "S1"}},
		"多一个维度": {{Field: api.FacetFieldActress, Value: "A"}, {Field: api.FacetFieldMaker, Value: "S1"}, {Field: api.FacetFieldLabel, Value: "L"}},
		"换一个值":  {{Field: api.FacetFieldActress, Value: "B"}, {Field: api.FacetFieldMaker, Value: "S1"}},
		// 两个维度的值互换: 每个维度的值都变了, 不能只比较值的集合
		"两个值互换": {{Field: api.FacetFieldActress, Value: "S1"}, {Field: api.FacetFieldMaker, Value: "A"}},
	} {
		fs := fs
		in := api.BrowseQueryInput{Limit: ptr(2), Cursor: twoCur, Facets: &fs}
		if _, err := queryPage(t, h, api.MediaTypeAv, in); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}

	// 完结状态: 不给 / true / false 是三个查询
	dramaCur := nextOf(t, h, api.MediaTypeDrama, api.BrowseQueryInput{Limit: ptr(2), IsCompleted: ptr(false)})
	for name, v := range map[string]*bool{"不给": nil, "true": ptr(true)} {
		if _, err := queryPage(t, h, api.MediaTypeDrama, api.BrowseQueryInput{Limit: ptr(2), IsCompleted: v, Cursor: dramaCur}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("isCompleted false 的游标拿到 %s 应 400, 实际 %v", name, err)
		}
	}

	// 宽松端点的游标 (没有查询摘要) 拿来 → 400
	if _, err := queryPage(t, h, api.MediaTypeAv, api.BrowseQueryInput{Cursor: ptr(shared.EncodeOffsetCursor(20))}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("宽松端点的游标应 400, 实际 %v", err)
	}
}

// 动漫: 旧字段 studios[X] 与 facets [{studio: X}] 是同一查询 (游标互通); 换了工作室 → 400。
func TestAnime组合筛选_游标与studios(t *testing.T) {
	h := filterHandler(&filterSpy{})
	viaStudios := &api.AnimeQueryV2Input{Limit: ptr(2), Studios: &[]string{"MAPPA"}}
	resp, err := h.QueryAnimeV2(adultCtx(), api.QueryAnimeV2RequestObject{Body: viaStudios})
	if err != nil {
		t.Fatal(err)
	}
	cur := api.MediaCardPage(resp.(api.QueryAnimeV2200JSONResponse)).NextCursor
	if cur == nil {
		t.Fatal("应有 nextCursor")
	}
	viaFacet := api.BrowseQueryInput{Limit: ptr(2), Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldStudio, Value: "MAPPA"}}, Cursor: cur}
	if _, err := queryPage(t, h, api.MediaTypeAnime, viaFacet); err != nil {
		t.Errorf("studios[MAPPA] 与 facets[{studio: MAPPA}] 是同一查询, 应 200, 实际 %v", err)
	}
	if _, err := h.QueryAnimeV2(adultCtx(), api.QueryAnimeV2RequestObject{Body: &api.AnimeQueryV2Input{Limit: ptr(2), Studios: &[]string{"WIT"}, Cursor: cur}}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("换了工作室应 400, 实际 %v", err)
	}
}
