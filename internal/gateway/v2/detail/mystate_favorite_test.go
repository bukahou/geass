package detail

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// fakeFav 只实现 Check 与 CheckRatings: 「能不能收藏 / 能不能打分」由它说了算 (模拟 favorite 的两张白名单)。
// 访客 (请求不带 x-user-id) 时 CheckRatings 与真实服务一样只回答 rateable。
type fakeFav struct {
	favoritev1connect.FavoriteServiceClient // 嵌入: 未覆盖的方法被调到就 panic
	favoritable                             bool
	favorited                               bool
	rateable                                bool
	ratings                                 map[int64]int32
	rateErr                                 error
}

func (f fakeFav) CheckRatings(_ context.Context, req *connect.Request[favoritev1.CheckRatingsRequest]) (*connect.Response[favoritev1.CheckRatingsResponse], error) {
	if f.rateErr != nil {
		return nil, f.rateErr
	}
	out := &favoritev1.CheckRatingsResponse{Rateable: f.rateable}
	if f.rateable && req.Header().Get("X-User-Id") != "" {
		for _, id := range req.Msg.GetMediaIds() {
			if s, ok := f.ratings[id]; ok {
				out.Ratings = append(out.Ratings, &favoritev1.MediaRating{MediaId: id, Stars: s})
			}
		}
	}
	return connect.NewResponse(out), nil
}

func (f fakeFav) Check(context.Context, *connect.Request[favoritev1.CheckRequest]) (*connect.Response[favoritev1.CheckResponse], error) {
	return connect.NewResponse(&favoritev1.CheckResponse{
		Status:      &favoritev1.FavoriteStatus{IsFavorited: f.favorited},
		Favoritable: f.favoritable,
	}), nil
}

// ⭐ 「能不能收藏」原样取自 favorite, ⛔ 网关不按自己的类型表判断 ——
// 以前没有这个字段, 作品页对不可收藏的类型也显示「收藏」, 点了必报 400 (2026-10-20 修)。
// 阴性对照: 网关若忽略 favoritable (恒为 true), 第一段断言失败。
func Test收藏态_能不能收藏取自favorite(t *testing.T) {
	ctx := loggedIn()

	s, _ := (&Handler{favorite: fakeFav{favoritable: false}}).myState(ctx, api.MediaTypeAlbum, 1)
	if s == nil || s.CanFavorite == nil || *s.CanFavorite {
		t.Fatalf("favorite 说不可收藏 ⇒ canFavorite=false, 实际 %+v", s)
	}
	if s.IsFavorited != nil {
		t.Fatalf("不可收藏时不该带 isFavorited, 实际 %v", *s.IsFavorited)
	}

	s, _ = (&Handler{favorite: fakeFav{favoritable: true, favorited: true}}).myState(ctx, api.MediaTypeAnime, 1)
	if s == nil || s.CanFavorite == nil || !*s.CanFavorite || s.IsFavorited == nil || !*s.IsFavorited {
		t.Fatalf("可收藏且已收藏 ⇒ canFavorite=true, isFavorited=true, 实际 %+v", s)
	}
}

// ⭐ 「能不能打分」原样取自 favorite (CheckRatings.rateable), ⛔ 网关不按自己的类型表判断;
// 「我的评分」只在可打分、已登录、打过分时出现。
// 阴性对照: 网关若忽略 rateable (恒为 true), 第一段断言失败; 若对没打分的也填 myRating, 第三段失败。
func Test评分态_能不能打取自favorite且我的评分只在打过分时出现(t *testing.T) {
	ctx := loggedIn()

	s, _ := (&Handler{favorite: fakeFav{favoritable: true, rateable: false}}).myState(ctx, api.MediaTypeAnime, 1)
	if s == nil || s.CanRate == nil || *s.CanRate || s.MyRating != nil {
		t.Fatalf("favorite 说不可打分 ⇒ canRate=false 且无 myRating, 实际 %+v", s)
	}

	s, _ = (&Handler{favorite: fakeFav{favoritable: true, rateable: true, ratings: map[int64]int32{7: 4}}}).myState(ctx, api.MediaTypeVoice, 7)
	if s == nil || s.CanRate == nil || !*s.CanRate || s.MyRating == nil || *s.MyRating != 4 {
		t.Fatalf("可打分且打过 4 星 ⇒ canRate=true, myRating=4, 实际 %+v", s)
	}

	s, _ = (&Handler{favorite: fakeFav{favoritable: true, rateable: true, ratings: map[int64]int32{8: 5}}}).myState(ctx, api.MediaTypeVoice, 7)
	if s == nil || s.CanRate == nil || !*s.CanRate || s.MyRating != nil {
		t.Fatalf("可打分但没打过这一部 ⇒ canRate=true 且无 myRating, 实际 %+v", s)
	}
}

// 访客: 带 canRate (作品页照常显示评分控件, 点了去登录), ⛔ 不带 myRating。
func Test评分态_访客只带能不能打(t *testing.T) {
	h := &Handler{favorite: fakeFav{favoritable: true, rateable: true, ratings: map[int64]int32{7: 4}}}
	s, _ := h.myState(context.Background(), api.MediaTypeVoice, 7)
	if s == nil || s.CanRate == nil || !*s.CanRate {
		t.Fatalf("访客也应拿到 canRate=true, 实际 %+v", s)
	}
	if s.MyRating != nil {
		t.Fatalf("访客不该带 myRating, 实际 %d", *s.MyRating)
	}
}

// 评分这一块取不到: canRate / myRating 省略 (⛔ 不给「不可打分」的默认值), 其余块照常。
func Test评分态_取不到时省略这一块(t *testing.T) {
	h := &Handler{favorite: fakeFav{favoritable: true, favorited: true, rateErr: connect.NewError(connect.CodeUnavailable, nil)}}
	s, _ := h.myState(loggedIn(), api.MediaTypeVoice, 7)
	if s == nil || s.CanFavorite == nil || !*s.CanFavorite {
		t.Fatalf("收藏这一块应照常, 实际 %+v", s)
	}
	if s.CanRate != nil || s.MyRating != nil {
		t.Fatalf("评分取不到时应省略 canRate / myRating, 实际 canRate=%v myRating=%v", s.CanRate, s.MyRating)
	}
}

