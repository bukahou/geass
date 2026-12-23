package browse

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 假动画下游: 按入库排序给 #11 #12; 按发布日排序 (今日一影的挑选) 只有一部 #11 ——
// 于是今日一影与新入库的第一部是同一部, 用来验证去重。详情的简介 = "简介-<id>"。
type featAnime struct {
	animev1connect.AnimeServiceClient
}

func (featAnime) ListByOrder(_ context.Context, r *connect.Request[animev1.ListByOrderRequest]) (*connect.Response[animev1.ListByOrderResponse], error) {
	if r.Msg.GetOrderBy() == animev1.OrderField_ORDER_FIELD_CREATED_AT {
		return connect.NewResponse(&animev1.ListByOrderResponse{Page: &animev1.Page{Total: 2,
			Items: []*animev1.Anime{{Id: 11, TitleCn: "a11"}, {Id: 12, TitleCn: "a12"}}}}), nil
	}
	return connect.NewResponse(&animev1.ListByOrderResponse{Page: &animev1.Page{Total: 1,
		Items: []*animev1.Anime{{Id: 11, TitleCn: "a11"}}}}), nil
}

func (featAnime) GetByID(_ context.Context, r *connect.Request[animev1.GetByIDRequest]) (*connect.Response[animev1.GetByIDResponse], error) {
	id := r.Msg.GetId()
	return connect.NewResponse(&animev1.GetByIDResponse{Detail: &animev1.AnimeDetail{
		Anime: &animev1.Anime{Id: id, Description: "简介-" + itoa64(id)}}}), nil
}

// 假电影下游: 新入库 #21 #22; #22 的详情取不到 (卡片应照出, 只是没有简介)。
// 按发布日排序时为空库 —— 今日一影只会落在动画上。
type featMovie struct {
	moviev1connect.MovieServiceClient
}

func (featMovie) ListByOrder(_ context.Context, r *connect.Request[moviev1.ListByOrderRequest]) (*connect.Response[moviev1.ListByOrderResponse], error) {
	if r.Msg.GetOrderBy() == moviev1.OrderField_ORDER_FIELD_CREATED_AT {
		return connect.NewResponse(&moviev1.ListByOrderResponse{Page: &moviev1.Page{Total: 2,
			Items: []*moviev1.Movie{{Id: 21, TitleCn: "m21"}, {Id: 22, TitleCn: "m22"}}}}), nil
	}
	return connect.NewResponse(&moviev1.ListByOrderResponse{Page: &moviev1.Page{}}), nil
}

func (featMovie) GetByID(_ context.Context, r *connect.Request[moviev1.GetByIDRequest]) (*connect.Response[moviev1.GetByIDResponse], error) {
	if r.Msg.GetId() == 22 {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("下游不可用"))
	}
	return connect.NewResponse(&moviev1.GetByIDResponse{Detail: &moviev1.MovieDetail{
		Movie: &moviev1.Movie{Id: r.Msg.GetId(), Description: "简介-" + itoa64(r.Msg.GetId())}}}), nil
}

// 假剧集下游: 整个不可用 —— 剧集这一类应缺席, 而不是让整段失败。
type featDramaDown struct {
	dramav1connect.DramaServiceClient
}

func (featDramaDown) ListByOrder(context.Context, *connect.Request[dramav1.ListByOrderRequest]) (*connect.Response[dramav1.ListByOrderResponse], error) {
	return nil, connect.NewError(connect.CodeUnavailable, errors.New("下游不可用"))
}

func featuredHandler() *Handler {
	return &Handler{media: &client.MediaClients{Anime: featAnime{}, Movie: featMovie{}, Drama: featDramaDown{}}}
}

func keysOf(items []api.FeaturedItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, string(it.Kind)+"/"+string(it.Card.MediaType)+"/"+itoa64(it.Card.MediaId))
	}
	return out
}

// ⭐ 阵容: 今日一影在最前; 新入库按类型交错 (动画, 电影, 动画, 电影 …); 同一部只出现一次;
// 剧集取不到时缺席, 其余照出。
func Test主打位_今日在前_交错_去重_一类失败不拖累整段(t *testing.T) {
	items, err := featuredHandler().featured(context.Background(), todayAt)
	if err != nil {
		t.Fatalf("一类失败不该让整段失败: %v", err)
	}
	got := keysOf(items)
	want := []string{"today/anime/11", "recent/movie/21", "recent/anime/12", "recent/movie/22"}
	if len(got) != len(want) {
		t.Fatalf("阵容应为 %v, 实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 张应为 %s, 实际 %s (全部: %v)", i, want[i], got[i], got)
		}
	}
}

// ⭐ 卡片带简介 (列表查询不带, 这里逐张取详情补上); 某一张取不到 → 照出, 只是没有简介。
// 阳性对照: 同一批里其它卡确实带上了 —— 否则"没有简介"可能只是整条补简介的路径没跑。
func Test主打位_卡片带简介_取不到的照出(t *testing.T) {
	items, _ := featuredHandler().featured(context.Background(), todayAt)
	byKey := map[string]api.MediaCard{}
	for _, it := range items {
		byKey[string(it.Card.MediaType)+"/"+itoa64(it.Card.MediaId)] = it.Card
	}
	for _, k := range []string{"anime/11", "anime/12", "movie/21"} {
		c, ok := byKey[k]
		if !ok || c.Description == nil || *c.Description == "" {
			t.Fatalf("%s 应带简介, 实际 %+v", k, c)
		}
	}
	if c, ok := byKey["movie/22"]; !ok || c.Description != nil {
		t.Fatalf("movie/22 详情取不到: 卡片应照出且不带简介, 实际 ok=%v %+v", ok, c)
	}
}

// ⭐ 主打位的第一张与 /browse/today 的左格是同一部 (共用 todayVideo) —— 两处一旦各挑各的,
// 首页与"今天"就会说着不同的"今天一部"。
func Test主打位_第一张与今天的左格一致(t *testing.T) {
	h := featuredHandler()
	pick, _, ok := h.todayVideo(context.Background(), todayAt, new(shared.Failures))
	items, _ := h.featured(context.Background(), todayAt)
	if !ok || len(items) == 0 || items[0].Kind != api.FeaturedKindToday {
		t.Fatalf("应有今日一影且排第一, 实际 ok=%v %v", ok, keysOf(items))
	}
	if items[0].Card.MediaType != pick.MediaType || items[0].Card.MediaId != pick.MediaId {
		t.Fatalf("主打位第一张 %s/%d 与今天左格 %s/%d 不一致", items[0].Card.MediaType, items[0].Card.MediaId, pick.MediaType, pick.MediaId)
	}
}

// ⭐ 私密内容不进首页: 新入库只取公开的影视三类。
func Test主打位_只取公开影视三类(t *testing.T) {
	want := map[api.MediaType]bool{api.MediaTypeAnime: true, api.MediaTypeMovie: true, api.MediaTypeDrama: true}
	if len(featuredTypes) != len(want) {
		t.Fatalf("新入库应只有动画 / 电影 / 剧集, 实际 %v", featuredTypes)
	}
	for _, mt := range featuredTypes {
		if !want[mt] {
			t.Fatalf("%s 不该进首页主打位", mt)
		}
	}
}
