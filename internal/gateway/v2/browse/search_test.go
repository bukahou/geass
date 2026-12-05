package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 假 anime (公开) / av (私密) 下游: 记下收到的 page / page_size, 按 total 切出这一页。
// ⚠️ 嵌入接口占位其余方法: 意外调到会 nil panic, ⛔ 不会静默通过。
type fakeAnimeSearch struct {
	animev1connect.AnimeServiceClient
	total int64
	calls []*animev1.SearchByKeywordRequest
}

func (f *fakeAnimeSearch) SearchByKeyword(_ context.Context, r *connect.Request[animev1.SearchByKeywordRequest]) (*connect.Response[animev1.SearchByKeywordResponse], error) {
	f.calls = append(f.calls, r.Msg)
	var items []*animev1.Anime
	for i := int64((r.Msg.Page-1)*r.Msg.PageSize) + 1; i <= f.total && len(items) < int(r.Msg.PageSize); i++ {
		items = append(items, &animev1.Anime{Id: i, TitleCn: "a"})
	}
	return connect.NewResponse(&animev1.SearchByKeywordResponse{Page: &animev1.Page{Items: items, Total: f.total}}), nil
}

type fakeAVSearch struct {
	avv1connect.AVServiceClient
	calls      int
	facetCalls []*avv1.ListFacetStatsRequest
}

// ListFacetStats 搜索里的「主演」命中: 记下收到的维度 / 关键词 / 上限, 回一位主演。
func (f *fakeAVSearch) ListFacetStats(_ context.Context, r *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	f.facetCalls = append(f.facetCalls, r.Msg)
	return connect.NewResponse(&avv1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{{Value: "神木麗", Count: 48, ImageUrl: "https://cdn/x.jpg"}}}), nil
}

func (f *fakeAVSearch) SearchByKeyword(_ context.Context, _ *connect.Request[avv1.SearchByKeywordRequest]) (*connect.Response[avv1.SearchByKeywordResponse], error) {
	f.calls++
	return connect.NewResponse(&avv1.SearchByKeywordResponse{Page: &avv1.Page{Items: []*avv1.AV{{Id: 1, Title: "x"}}, Total: 1}}), nil
}

func searchHandler(anime *fakeAnimeSearch, av *fakeAVSearch) *Handler {
	return &Handler{media: &client.MediaClients{Anime: anime, Av: av}}
}

func ptrOf[T any](v T) *T { return &v }

func search(t *testing.T, h *Handler, ctx context.Context, p api.SearchAllParams) ([]api.SearchGroup, error) {
	t.Helper()
	resp, err := h.SearchAll(ctx, api.SearchAllRequestObject{Params: p})
	if err != nil {
		return nil, err
	}
	return resp.(api.SearchAll200JSONResponse).Groups, nil
}

// ⭐⭐ 公开 / 私密分开 (用户 2026-10-11 裁定): 同一个 types 过滤器, 公开域只调公开类型, 私密域只调成人类型。
func Test搜索_公开与私密分开(t *testing.T) {
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	anime, av := &fakeAnimeSearch{total: 3}, &fakeAVSearch{}
	h := searchHandler(anime, av)

	groups, err := search(t, h, adult, api.SearchAllParams{Q: "x", Types: ptrOf("anime,av")})
	if err != nil || len(groups) != 1 || groups[0].MediaType != api.MediaTypeAnime || av.calls != 0 {
		t.Fatalf("缺省 (公开) 域只应返回 anime 且不调 av; groups=%+v av.calls=%d err=%v", groups, av.calls, err)
	}
	groups, err = search(t, h, adult, api.SearchAllParams{Q: "x", Types: ptrOf("anime,av"), Domain: ptrOf(api.ContentDomainPrivate)})
	if err != nil || len(groups) != 1 || groups[0].MediaType != api.MediaTypeAv || len(anime.calls) != 1 {
		t.Fatalf("私密域只应返回 av 且不再调 anime; groups=%+v anime.calls=%d err=%v", groups, len(anime.calls), err)
	}
}

// ⛔ 无 content:adult 请求私密域 = 403, 且【在取数之前】(media 为 nil 不 panic 即证据); 空查询也一样拦。
func Test搜索_私密域无权限403(t *testing.T) {
	plain := shared.WithPermissionSet(context.Background())
	for _, q := range []string{"x", ""} {
		_, err := search(t, &Handler{}, plain, api.SearchAllParams{Q: q, Domain: ptrOf(api.ContentDomainPrivate)})
		if got := code(t, err); got != connect.CodePermissionDenied {
			t.Fatalf("q=%q: 期望 permission_denied, 实际 %v", q, err)
		}
	}
}

// ⭐ 每组带 total 与 nextCursor; 用该游标 + 单类型翻页, 第二页从 offset 5 开始, 最后一页不再给游标。
func Test搜索_每组总数与分页(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background())
	anime := &fakeAnimeSearch{total: 7}
	h := searchHandler(anime, nil)

	g, err := search(t, h, ctx, api.SearchAllParams{Q: "x", Types: ptrOf("anime"), Limit: ptrOf(5)})
	if err != nil || len(g) != 1 || g[0].Total != 7 || len(g[0].Items) != 5 || g[0].NextCursor == nil {
		t.Fatalf("第一页应 5 条、total=7、有下一页游标; 实际 %+v err=%v", g, err)
	}
	g, err = search(t, h, ctx, api.SearchAllParams{Q: "x", Types: ptrOf("anime"), Limit: ptrOf(5), Cursor: g[0].NextCursor})
	if err != nil || len(g) != 1 || len(g[0].Items) != 2 || g[0].NextCursor != nil {
		t.Fatalf("第二页应 2 条且无游标; 实际 %+v err=%v", g, err)
	}
	if last := anime.calls[len(anime.calls)-1]; last.Page != 2 || last.PageSize != 5 {
		t.Fatalf("第二页应下发 page=2 size=5, 实际 page=%d size=%d", last.Page, last.PageSize)
	}
}

// ⚠️ 游标只对单类型有效: 多类型 + cursor ⇒ 400 (阳性对照: 单类型 + 同一游标不报错)。
func Test搜索_多类型带游标报400(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background())
	cur := shared.EncodeOffsetCursor(5)
	_, err := search(t, searchHandler(&fakeAnimeSearch{total: 9}, nil), ctx, api.SearchAllParams{Q: "x", Types: ptrOf("anime,drama"), Cursor: &cur})
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("多类型 + cursor 期望 invalid_argument, 实际 %v", err)
	}
	if _, err := search(t, searchHandler(&fakeAnimeSearch{total: 9}, nil), ctx, api.SearchAllParams{Q: "x", Types: ptrOf("anime"), Cursor: &cur}); err != nil {
		t.Fatalf("单类型 + cursor 不应报错: %v", err)
	}
}

// ⭐ 私密域第一页另给「主演」命中: 关键词原样交给下游的 ListFacetStats (维度 = 主演), 结果带部数与配图;
// 公开域、翻页 (带 cursor) 都不给 —— 阳性对照: 第一页确实给了。
func Test搜索_私密域给主演命中(t *testing.T) {
	adult := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	av := &fakeAVSearch{}
	h := searchHandler(&fakeAnimeSearch{total: 1}, av)
	resp, err := h.SearchAll(adult, api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "神木", Types: ptrOf("av"), Domain: ptrOf(api.ContentDomainPrivate)}})
	if err != nil {
		t.Fatal(err)
	}
	got := resp.(api.SearchAll200JSONResponse).Actresses
	if got == nil || len(*got) != 1 || (*got)[0].Name != "神木麗" || (*got)[0].Count != 48 || (*got)[0].ImageUrl == nil {
		t.Fatalf("私密域第一页应带主演命中, 实际 %+v", got)
	}
	if c := av.facetCalls[0]; c.GetDim() != facetv1.Dim_DIM_ACTRESS || c.GetKeyword() != "神木" || c.GetLimit() != searchActressMax {
		t.Fatalf("下游参数不符: %+v", c)
	}
	cur := shared.EncodeOffsetCursor(5)
	resp, err = h.SearchAll(adult, api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "神木", Types: ptrOf("av"), Domain: ptrOf(api.ContentDomainPrivate), Cursor: &cur}})
	if err != nil || resp.(api.SearchAll200JSONResponse).Actresses != nil {
		t.Fatalf("翻页不该再给主演命中: %+v %v", resp, err)
	}
	resp, err = h.SearchAll(adult, api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "神木", Types: ptrOf("anime,av")}})
	if err != nil || resp.(api.SearchAll200JSONResponse).Actresses != nil || len(av.facetCalls) != 1 {
		t.Fatalf("公开域不该给主演命中: %+v %v calls=%d", resp, err, len(av.facetCalls))
	}
}
