package browse

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"connectrpc.com/connect"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// queryAnime 打 /browse/anime/query (访客即可, 动漫是公开类型), 返回下游收到的条件与这一页。
func queryAnime(t *testing.T, in api.AnimeQueryV2Input) (*filterSpy, api.MediaCardPage) {
	t.Helper()
	spy := &filterSpy{}
	resp, err := filterHandler(spy).QueryAnimeV2(context.Background(), api.QueryAnimeV2RequestObject{Body: &in})
	if err != nil {
		t.Fatalf("%+v: %v", in, err)
	}
	return spy, api.MediaCardPage(resp.(api.QueryAnimeV2200JSONResponse))
}

// ⭐ 动漫与其余类型同一条路: 同一张能力表、同一条下游 ListByFilter (⛔ 不再走 Anime.Query)。
// 三种排序各送对; 不给 order = 能力表的默认 (入库倒序, 与其余类型相同)。
func TestAnime组合筛选_排序(t *testing.T) {
	for order, want := range map[api.BrowseOrder]facetv1.Sort{
		api.BrowseOrderRatingDesc:  facetv1.Sort_SORT_RATING_DESC,
		api.BrowseOrderReleaseDesc: facetv1.Sort_SORT_RELEASE_DESC,
		api.BrowseOrderAddedDesc:   facetv1.Sort_SORT_ADDED_DESC,
	} {
		spy, _ := queryAnime(t, api.AnimeQueryV2Input{Order: &order})
		if spy.got.GetSort() != want {
			t.Errorf("order=%s 应送 %s, 实际 %s", order, want, spy.got.GetSort())
		}
	}
	if spy, _ := queryAnime(t, api.AnimeQueryV2Input{}); spy.got.GetSort() != facetv1.Sort_SORT_ADDED_DESC {
		t.Errorf("不传 order 应送入库倒序, 实际 %s", spy.got.GetSort())
	}
}

// ⭐ years 是真正的多选 (任一年命中): 全部年份原样送下去, ⛔ 不再只取第一个。
func TestAnime组合筛选_年份多选(t *testing.T) {
	spy, _ := queryAnime(t, api.AnimeQueryV2Input{Years: &[]int{2024, 2019, 2026}})
	if !slices.Equal(spy.got.GetYears(), []int32{2024, 2019, 2026}) {
		t.Errorf("三个年份都应送下去, 实际 %v", spy.got.GetYears())
	}
}

// 完结状态交给下游 (在 WHERE 里筛), total 是下游的总数; 不传时下游收到「没设」(⛔ 不是 false)。
func TestAnime组合筛选_完结交给下游且带总数(t *testing.T) {
	spy, page := queryAnime(t, api.AnimeQueryV2Input{IsCompleted: ptr(true)})
	if spy.got.IsCompleted == nil || !*spy.got.IsCompleted {
		t.Fatalf("下游应收到 is_completed=true, 实际 %+v", spy.got)
	}
	if len(page.Items) != 2 || page.Total == nil || *page.Total != 37 {
		t.Fatalf("应原样 2 张、total 37, 实际 %+v", page)
	}
	spy, _ = queryAnime(t, api.AnimeQueryV2Input{})
	if spy.got.IsCompleted != nil {
		t.Fatalf("不传 isCompleted 时下游应收到「没设」, 实际 %v", *spy.got.IsCompleted)
	}
}

// Web 现在发的请求形状 (order=rating_desc + isCompleted + limit + 上一页的 cursor) 照常可用。
func TestAnime组合筛选_Web现有请求(t *testing.T) {
	spy, page := queryAnime(t, api.AnimeQueryV2Input{Order: ptr(api.BrowseOrderRatingDesc), IsCompleted: ptr(false), Limit: ptr(2)})
	if spy.got.GetSort() != facetv1.Sort_SORT_RATING_DESC || spy.got.IsCompleted == nil || *spy.got.IsCompleted || page.NextCursor == nil {
		t.Fatalf("第一页不对: %+v %+v", spy.got, page)
	}
	spy, _ = queryAnime(t, api.AnimeQueryV2Input{Order: ptr(api.BrowseOrderRatingDesc), IsCompleted: ptr(false), Limit: ptr(2), Cursor: page.NextCursor})
	if spy.page != 2 || spy.size != 2 {
		t.Fatalf("续翻应取第 2 页, 实际 page=%d size=%d", spy.page, spy.size)
	}
	// 首页 Top 10 的形状 (只有 order + limit)
	if spy, _ := queryAnime(t, api.AnimeQueryV2Input{Order: ptr(api.BrowseOrderRatingDesc), Limit: ptr(10)}); spy.size != 10 {
		t.Fatalf("limit 10 应送 10, 实际 %d", spy.size)
	}
}

// 旧字段 studios: 一个 = facets 里一项 {studio}; 空数组 = 没给; 多于一个、或 facets 里也有 studio → 400 (⛔ 不静默只取第一个)。
func TestAnime组合筛选_旧字段studios(t *testing.T) {
	spy, _ := queryAnime(t, api.AnimeQueryV2Input{Studios: &[]string{"MAPPA"}})
	if fs := spy.got.GetFacets(); len(fs) != 1 || fs[0].GetDim() != facetv1.Dim_DIM_STUDIO || fs[0].GetValue() != "MAPPA" {
		t.Errorf("studios 一个应等于 facets [studio], 实际 %+v", spy.got)
	}
	spy, _ = queryAnime(t, api.AnimeQueryV2Input{Studios: &[]string{}})
	if len(spy.got.GetFacets()) != 0 {
		t.Errorf("空数组应是没给, 实际 %+v", spy.got)
	}
	h := &Handler{} // 400 都在取数之前 (media 为 nil, 打下游就 panic)
	for name, in := range map[string]api.AnimeQueryV2Input{
		"两个工作室":                      {Studios: &[]string{"MAPPA", "WIT"}},
		"studios 与 facets 里的 studio": {Studios: &[]string{"MAPPA"}, Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldStudio, Value: "WIT"}}},
	} {
		in := in
		if _, err := h.QueryAnimeV2(context.Background(), api.QueryAnimeV2RequestObject{Body: &in}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s 应 400, 实际 %v", name, err)
		}
	}
}

// ⛔ 与其余类型同一套校验: 不认识的 order、越界的 limit、乱写的 cursor、超过上限的数组、动漫没有的条件一律 400,
// 都在取数之前 (media 为 nil, 打下游就 panic)。
func TestAnime组合筛选_不合法参数400(t *testing.T) {
	h := &Handler{}
	many := make([]int64, maxFacetTags+1)
	manyYears := make([]int, maxFilterYears+1)
	for i := range manyYears {
		manyYears[i] = 2000 + i
	}
	for name, in := range map[string]api.AnimeQueryV2Input{
		"不认识的 order":  {Order: ptr(api.BrowseOrder("popular"))},
		"limit 0":     {Limit: ptr(0)},
		"limit 51":    {Limit: ptr(51)},
		"乱写的 cursor":  {Cursor: ptr("abc")},
		"tagIds 超过上限": {TagIds: &many},
		"years 超过上限":  {Years: &manyYears},
		"年代":          {Decades: &[]int{1990}},
		"题材与没有题材同给":   {TagIds: &[]int64{1}, NoTags: ptr(true)},
		"年份与年份未知同给":   {Years: &[]int{2024}, YearUnknown: ptr(true)},
		"导演维度":        {Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldDirector, Value: "x"}}},
		"工作室两次":       {Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldStudio, Value: "MAPPA"}, {Field: api.FacetFieldStudio, Value: "WIT"}}},
	} {
		in := in
		if _, err := h.QueryAnimeV2(context.Background(), api.QueryAnimeV2RequestObject{Body: &in}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s 应 400, 实际 %v", name, err)
		}
	}
}

// ⭐ BrowseQueryInput 的每个字段动漫都收、都原样转过去 —— 契约用 allOf 复用了 schema,
// 而 Go 侧是两个结构体, 将来 BrowseQueryInput 加字段时这里提醒同步 animeQueryInput。
func TestAnime组合筛选_请求体字段与BrowseQueryInput一致(t *testing.T) {
	bt := reflect.TypeOf(api.BrowseQueryInput{})
	src := reflect.New(reflect.TypeOf(api.AnimeQueryV2Input{})).Elem()
	for i := 0; i < bt.NumField(); i++ {
		f := bt.Field(i)
		af := src.FieldByName(f.Name)
		if !af.IsValid() || af.Type() != f.Type {
			t.Fatalf("AnimeQueryV2Input 缺字段 %s (或类型不同): 契约的 allOf 应复用 BrowseQueryInput", f.Name)
		}
		// 每个字段填一个非零值
		v := reflect.New(f.Type.Elem())
		switch v.Elem().Kind() {
		case reflect.Slice:
			v.Elem().Set(reflect.MakeSlice(f.Type.Elem(), 1, 1))
		case reflect.String:
			v.Elem().SetString("x")
		case reflect.Int:
			v.Elem().SetInt(7)
		case reflect.Bool:
			v.Elem().SetBool(true)
		}
		af.Set(v)
	}
	body := src.Addr().Interface().(*api.AnimeQueryV2Input)
	in, err := animeQueryInput(body)
	if err != nil {
		t.Fatal(err)
	}
	got := reflect.ValueOf(*in)
	for i := 0; i < bt.NumField(); i++ {
		name := bt.Field(i).Name
		if got.Field(i).IsNil() || got.Field(i).Pointer() != src.FieldByName(name).Pointer() {
			t.Errorf("animeQueryInput 没把 %s 转过去", name)
		}
	}
}
