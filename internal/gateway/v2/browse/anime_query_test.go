package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fakeAnimeQuery 记下 Query 送下去的请求; 回一页「完结与连载混在一起」的结果与总数 37。
type fakeAnimeQuery struct {
	animev1connect.AnimeServiceClient
	got *animev1.QueryRequest
}

func (f *fakeAnimeQuery) Query(_ context.Context, r *connect.Request[animev1.QueryRequest]) (*connect.Response[animev1.QueryResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&animev1.QueryResponse{Page: &animev1.Page{
		Items: []*animev1.Anime{{Id: 1, TitleCn: "a", IsCompleted: true}, {Id: 2, TitleCn: "b"}},
		Total: 37,
	}}), nil
}

func queryAnime(t *testing.T, in api.AnimeQueryV2Input) (*fakeAnimeQuery, api.MediaCardPage) {
	t.Helper()
	fake := &fakeAnimeQuery{}
	h := &Handler{media: &client.MediaClients{Anime: fake}}
	resp, err := h.QueryAnimeV2(context.Background(), api.QueryAnimeV2RequestObject{Body: &in})
	if err != nil {
		t.Fatal(err)
	}
	return fake, api.MediaCardPage(resp.(api.QueryAnimeV2200JSONResponse))
}

// 三种排序各送对下游的排序字段; 不传 = 首播倒序。
func TestAnime组合筛选_排序(t *testing.T) {
	for order, want := range map[api.AnimeQueryV2InputOrder]animev1.OrderField{
		api.AnimeQueryV2InputOrderRatingDesc:  animev1.OrderField_ORDER_FIELD_RATING,
		api.AnimeQueryV2InputOrderReleaseDesc: animev1.OrderField_ORDER_FIELD_RELEASE_DATE,
		api.AnimeQueryV2InputOrderAddedDesc:   animev1.OrderField_ORDER_FIELD_CREATED_AT,
	} {
		fake, _ := queryAnime(t, api.AnimeQueryV2Input{Order: &order})
		if fake.got.GetOrderBy() != want {
			t.Errorf("order=%s 应送 %s, 实际 %s", order, want, fake.got.GetOrderBy())
		}
	}
	if fake, _ := queryAnime(t, api.AnimeQueryV2Input{}); fake.got.GetOrderBy() != animev1.OrderField_ORDER_FIELD_RELEASE_DATE {
		t.Errorf("不传 order 应送 RELEASE_DATE, 实际 %s", fake.got.GetOrderBy())
	}
}

// ⭐ 完结筛选交给下游 (在 WHERE 里筛), 网关不再按页过滤: 每页是筛完的、total 是下游给的筛完的总数。
// 不传 isCompleted 时下游收到的是「没设」, ⛔ 不是 false (那会只剩连载中的)。
func TestAnime组合筛选_完结交给下游且带总数(t *testing.T) {
	done := true
	fake, page := queryAnime(t, api.AnimeQueryV2Input{IsCompleted: &done})
	if fake.got.IsCompleted == nil || !*fake.got.IsCompleted {
		t.Fatalf("下游应收到 is_completed=true, 实际 %+v", fake.got)
	}
	if len(page.Items) != 2 {
		t.Fatalf("网关不该再按页过滤 (下游已筛), 应原样 2 张, 实际 %d", len(page.Items))
	}
	if page.Total == nil || *page.Total != 37 {
		t.Fatalf("total 应是下游的 37, 实际 %v", page.Total)
	}
	fake, page = queryAnime(t, api.AnimeQueryV2Input{})
	if fake.got.IsCompleted != nil {
		t.Fatalf("不传 isCompleted 时下游应收到「没设」, 实际 %v", *fake.got.IsCompleted)
	}
	if page.Total == nil || *page.Total != 37 {
		t.Fatalf("不带筛选也给 total, 实际 %v", page.Total)
	}
}

// ⛔ 不认识的 order、越界的 limit、不是 nextCursor 的 cursor、超过上限的数组一律 400, 不回落到默认值;
// 都在取数之前 (media 为 nil, 打下游就 panic)。
func TestAnime组合筛选_不合法参数400(t *testing.T) {
	h := &Handler{}
	popular := api.AnimeQueryV2InputOrder("popular")
	other := shared.EncodeOffsetCursor(20)
	many := make([]int64, maxAnimeQueryItems+1)
	manyYears := make([]int, maxAnimeQueryItems+1)
	for name, in := range map[string]api.AnimeQueryV2Input{
		"不认识的 order":  {Order: &popular},
		"limit 0":     {Limit: ptr(0)},
		"limit 51":    {Limit: ptr(51)},
		"乱写的 cursor":  {Cursor: ptr("abc")},
		"翻页时换了 limit": {Limit: ptr(30), Cursor: &other},
		"tagIds 超过上限": {TagIds: &many},
		"years 超过上限":  {Years: &manyYears},
	} {
		in := in
		if _, err := h.QueryAnimeV2(context.Background(), api.QueryAnimeV2RequestObject{Body: &in}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s 应 400, 实际 %v", name, err)
		}
	}
}

// 合法的翻页照常: 上一页的 nextCursor 原样带回 = 下一页 (page 2)。
func TestAnime组合筛选_合法翻页(t *testing.T) {
	cur := shared.EncodeOffsetCursor(20)
	fake, _ := queryAnime(t, api.AnimeQueryV2Input{Limit: ptr(20), Cursor: &cur})
	if fake.got.GetPage() != 2 || fake.got.GetPageSize() != 20 {
		t.Fatalf("应取第 2 页 (每页 20), 实际 page=%d size=%d", fake.got.GetPage(), fake.got.GetPageSize())
	}
}
