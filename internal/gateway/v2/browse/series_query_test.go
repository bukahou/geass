package browse

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== 里番系列合并列表 (/browse/uraanime/series-query) =====

// 假下游: 记下收到的条件与页码, 回一页 2 项 (一个系列、一部单卷), 系列数 5、单卷数 7。
func (f fakeUraFilter) ListSeriesByFilter(_ context.Context, r *connect.Request[uraanimev1.ListSeriesByFilterRequest]) (*connect.Response[uraanimev1.ListSeriesByFilterResponse], error) {
	f.got = r.Msg.GetFilter()
	f.page, f.size = r.Msg.GetPage(), r.Msg.GetPageSize()
	return connect.NewResponse(&uraanimev1.ListSeriesByFilterResponse{
		Items: []*uraanimev1.SeriesListItem{
			{Item: &uraanimev1.SeriesListItem_Series{Series: seriesCardFixture}},
			{Item: &uraanimev1.SeriesListItem_Single{Single: &uraanimev1.UraAnime{Id: 9, TitleJp: "単巻", CoverUrl: "https://cdn/9.jpg", Volume: 1}}},
		},
		SeriesTotal: 5, SingleTotal: 7,
	}), nil
}

var seriesCardFixture = &uraanimev1.SeriesCard{
	Series: "黒獣", VolumeCount: 7, MatchedCount: 2, CoverUrls: []string{"https://cdn/a.jpg", "https://cdn/b.jpg", "https://cdn/c.jpg"},
	Maker: "ピンクパイナップル", LatestReleaseDate: timestamppb.New(time.Date(2021, 10, 29, 0, 0, 0, 0, shared.SiteZone)),
	FirstYear: 2012, LastYear: 2021, FirstVolumeId: 23,
}

func seriesPage(t *testing.T, h *Handler, ctx context.Context, in api.BrowseQueryInput) (api.UraanimeSeriesPage, error) {
	t.Helper()
	resp, err := h.QueryUraanimeSeries(ctx, api.QueryUraanimeSeriesRequestObject{Body: &in})
	if err != nil {
		return api.UraanimeSeriesPage{}, err
	}
	return api.UraanimeSeriesPage(resp.(api.QueryUraanimeSeries200JSONResponse)), nil
}

// 形状: 每一项 series 与 card 恰好一个; 系列卡片的字段原样翻过来 (发布日按 JST 写成 YYYY-MM-DD);
// 总数 = 系列数 + 单卷数; 条件与 /query 同一份能力表翻出来的一样。
func Test系列合并_形状与总数(t *testing.T) {
	spy := &filterSpy{}
	h := filterHandler(spy)
	in := api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3}, Order: ptr(api.BrowseOrderReleaseDesc),
		Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldMaker, Value: "Queen Bee"}}}
	page, err := seriesPage(t, h, adultCtx(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].Series == nil || page.Items[0].Card != nil || page.Items[1].Card == nil || page.Items[1].Series != nil {
		t.Fatalf("应是 [系列, 单卷] 各给一个字段, 实际 %+v", page.Items)
	}
	s := page.Items[0].Series
	want := api.UraanimeSeriesCard{
		Series: "黒獣", VolumeCount: 7, MatchedCount: 2, CoverUrls: []string{"https://cdn/a.jpg", "https://cdn/b.jpg", "https://cdn/c.jpg"},
		Maker: ptr("ピンクパイナップル"), LatestReleaseDate: ptr("2021-10-29"), FirstYear: ptr(2012), LastYear: ptr(2021), FirstVolumeId: 23,
	}
	gotJSON, _ := json.Marshal(s)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("系列卡片\n 实际 %s\n 期望 %s", gotJSON, wantJSON)
	}
	if c := page.Items[1].Card; c.MediaType != api.MediaTypeUraanime || c.MediaId != 9 || c.Title != "単巻" {
		t.Errorf("单卷应是里番卡片, 实际 %+v", c)
	}
	if page.SeriesTotal != 5 || page.SingleTotal != 7 || page.Total != 12 {
		t.Errorf("总数应 5 / 7 / 12, 实际 %d / %d / %d", page.SeriesTotal, page.SingleTotal, page.Total)
	}
	if page.NextCursor == nil {
		t.Error("拿满一页应有 nextCursor")
	}
	// 条件: 与 /query 对同一请求体翻出的下游条件逐字段相同 (同一张能力表)
	f, err := browseFilterCaps[api.MediaTypeUraanime].filterOf(api.MediaTypeUraanime, &in)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(spy.got, f) || spy.page != 1 || spy.size != 2 {
		t.Errorf("送下游的条件 / 页码不对: %v page=%d size=%d", spy.got, spy.page, spy.size)
	}
}

// 系列卡片没有制作 / 发布日 / 年份 / 封面时: 可选字段省略, coverUrls 是空数组 (必填字段, ⛔ 不发 null)。
func Test系列合并_不知道的字段省略(t *testing.T) {
	got := seriesCardOf(&uraanimev1.SeriesCard{Series: "x", VolumeCount: 2, MatchedCount: 1, FirstVolumeId: 3})
	b, _ := json.Marshal(got)
	if string(b) != `{"coverUrls":[],"firstVolumeId":3,"matchedCount":1,"series":"x","volumeCount":2}` {
		t.Errorf("实际 %s", b)
	}
}

// 下游给了空的一项 (既不是系列也不是单卷) → 报错, ⛔ 不静默丢掉。
func Test系列合并_空的一项报错(t *testing.T) {
	if _, err := seriesEntriesOf([]*uraanimev1.SeriesListItem{{}}); err == nil {
		t.Fatal("空的一项应报错")
	}
}

// 门禁在一切校验与取数之前: 访客 401、无权限 403 (media 为 nil, 打下游就 panic)。
func Test系列合并_门禁(t *testing.T) {
	h := &Handler{}
	guest := shared.WithPermissions(context.Background(), http.Header{}, nil)
	noPerm := shared.WithPermissionSet(context.Background())
	bad := api.BrowseQueryInput{Order: ptr(api.BrowseOrderRatingDesc)}
	if _, err := seriesPage(t, h, guest, bad); code(t, err) != connect.CodeUnauthenticated {
		t.Errorf("访客应 401, 实际 %v", err)
	}
	if _, err := seriesPage(t, h, noPerm, bad); code(t, err) != connect.CodePermissionDenied {
		t.Errorf("无权限应 403, 实际 %v", err)
	}
}

// 不合法的条件与翻页参数 400 (与 /query 的 uraanime 同一张能力表), 都在取数之前。
func Test系列合并_不合法400(t *testing.T) {
	h := &Handler{}
	for name, in := range map[string]api.BrowseQueryInput{
		"评分排序 (里番没有)":         {Order: ptr(api.BrowseOrderRatingDesc)},
		"不认识的排序":              {Order: ptr(api.BrowseOrder("hot"))},
		"维度 actress (里番没有)":   {Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldActress, Value: "x"}}},
		"维度值为空":               {Facets: &[]api.BrowseFacetFilter{{Field: api.FacetFieldSeries, Value: " "}}},
		"按年代筛 (里番按单年)":        {Decades: &[]int{2010}},
		"完结状态 (里番没有)":         {IsCompleted: ptr(true)},
		"tagIds 与 noTags":     {TagIds: &[]int64{1}, NoTags: ptr(true)},
		"years 与 yearUnknown": {Years: &[]int{2020}, YearUnknown: ptr(true)},
		"limit 0":             {Limit: ptr(0)},
		"limit 51":            {Limit: ptr(51)},
		"乱写的 cursor":          {Cursor: ptr("abc")},
	} {
		if _, err := seriesPage(t, h, adultCtx(), in); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
}

// ⭐ 游标与 /query 互不通用 (同一组条件也不行); 同端点同条件续翻 200 且送下游第 2 页; 换条件 400。
func Test系列合并_游标只认本端点(t *testing.T) {
	spy := &filterSpy{}
	h := filterHandler(spy)
	base := api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3, 1}}

	seriesCur, err := seriesPage(t, h, adultCtx(), base)
	if err != nil || seriesCur.NextCursor == nil {
		t.Fatalf("第一页应有 nextCursor: %v", err)
	}
	queryCur := nextOf(t, h, api.MediaTypeUraanime, base)

	// 阳性对照: 同端点同条件 (不同写法) 续翻
	same := api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{1, 3, 1}, Cursor: seriesCur.NextCursor}
	if _, err := seriesPage(t, h, adultCtx(), same); err != nil {
		t.Fatalf("同条件续翻应 200, 实际 %v", err)
	}
	if spy.page != 2 || spy.size != 2 {
		t.Fatalf("续翻应取第 2 页, 实际 page=%d size=%d", spy.page, spy.size)
	}

	withCur := func(c *string) api.BrowseQueryInput { in := base; in.Cursor = c; return in }
	if _, err := seriesPage(t, h, adultCtx(), withCur(queryCur)); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("/query 的游标拿来应 400, 实际 %v", err)
	}
	if _, err := queryPage(t, h, api.MediaTypeUraanime, withCur(seriesCur.NextCursor)); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("这里的游标拿去 /query 应 400, 实际 %v", err)
	}
	other := api.BrowseQueryInput{Limit: ptr(2), TagIds: &[]int64{3}, Cursor: seriesCur.NextCursor}
	if _, err := seriesPage(t, h, adultCtx(), other); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("换了条件应 400, 实际 %v", err)
	}
	if _, err := seriesPage(t, h, adultCtx(), api.BrowseQueryInput{Cursor: ptr(shared.EncodeOffsetCursor(20))}); code(t, err) != connect.CodeInvalidArgument {
		t.Errorf("宽松端点的游标应 400, 实际 %v", err)
	}
}

// 不给 body 与给空 body 相同 (默认排序, 第一页)。
func Test系列合并_不给body(t *testing.T) {
	spy := &filterSpy{}
	h := &Handler{media: &client.MediaClients{UraAnime: fakeUraFilter{filterSpy: spy}}}
	if _, err := h.QueryUraanimeSeries(adultCtx(), api.QueryUraanimeSeriesRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if spy.got.GetSort().String() != "SORT_ADDED_DESC" || spy.page != 1 || spy.size != 20 {
		t.Errorf("应是默认排序第一页 (20), 实际 %v page=%d size=%d", spy.got, spy.page, spy.size)
	}
}

var _ uraanimev1connect.UraAnimeServiceClient = fakeUraFilter{}
