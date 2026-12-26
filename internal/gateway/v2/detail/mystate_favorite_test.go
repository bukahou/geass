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
	levels                                  []*favoritev1.RatingLevel // 可打分时给的档位 (与人无关, 访客也给)
	rateErr                                 error
}

func (f fakeFav) CheckRatings(_ context.Context, req *connect.Request[favoritev1.CheckRatingsRequest]) (*connect.Response[favoritev1.CheckRatingsResponse], error) {
	if f.rateErr != nil {
		return nil, f.rateErr
	}
	out := &favoritev1.CheckRatingsResponse{Rateable: f.rateable}
	if f.rateable {
		out.Levels = f.levels
	}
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

// favoriteLevels favorite 现行档位的替身: 1–2 星不再推荐。
func favoriteLevels() []*favoritev1.RatingLevel {
	return []*favoritev1.RatingLevel{{Stars: 1, NotRecommended: true}, {Stars: 2, NotRecommended: true}, {Stars: 3}, {Stars: 4}, {Stars: 5}}
}

// ⭐ 星级清单原样取自 favorite 的档位: 每星一项、从低到高, 「不再推荐」的档带说明, 其余不带; 访客也给。
// 换一组档位 (只有 1 星) 说明跟着变 —— 门槛不在网关。不可打分不给; 能打分却没给档位 ⇒ 省略清单 (canRate 照给)。
func Test评分态_星级清单与说明取自favorite的档位(t *testing.T) {
	notesOf := func(s *api.MyMediaState) map[int]string {
		t.Helper()
		if s == nil || s.RatingLevels == nil {
			t.Fatalf("应有 ratingLevels, 实际 %+v", s)
		}
		out := map[int]string{}
		for i, l := range *s.RatingLevels {
			if l.Stars != i+1 {
				t.Fatalf("第 %d 项应是 %d 星, 实际 %d", i, i+1, l.Stars)
			}
			if l.Note != nil {
				out[l.Stars] = *l.Note
			}
			// 稳定的字段每一档都给 (客户端据此用自己的文案), 与带不带说明是同一件事
			if l.NotRecommended == nil || *l.NotRecommended != (l.Note != nil) {
				t.Fatalf("%d 星: notRecommended 应为 %v, 实际 %v", l.Stars, l.Note != nil, l.NotRecommended)
			}
		}
		return out
	}
	for name, ctx := range map[string]context.Context{"登录": loggedIn(), "访客": context.Background()} {
		s, _ := (&Handler{favorite: fakeFav{favoritable: true, rateable: true, levels: favoriteLevels()}}).myState(ctx, api.MediaTypeVoice, 7)
		notes := notesOf(s)
		if len(*s.RatingLevels) != 5 || len(notes) != 2 || notes[1] != "以后不再推荐这一集" || notes[2] != "以后不再推荐这一集" {
			t.Fatalf("%s: 应 5 档且只有 1、2 星带「以后不再推荐这一集」, 实际 %v", name, notes)
		}
	}

	only1 := []*favoritev1.RatingLevel{{Stars: 1, NotRecommended: true}, {Stars: 2}, {Stars: 3}}
	s, _ := (&Handler{favorite: fakeFav{favoritable: true, rateable: true, levels: only1}}).myState(loggedIn(), api.MediaTypeVoice, 7)
	if notes := notesOf(s); len(*s.RatingLevels) != 3 || len(notes) != 1 || notes[1] == "" {
		t.Fatalf("favorite 只标 1 星 ⇒ 只有 1 星带说明, 实际 %v", notes)
	}

	s, _ = (&Handler{favorite: fakeFav{favoritable: true, rateable: false, levels: favoriteLevels()}}).myState(loggedIn(), api.MediaTypeAnime, 1)
	if s == nil || s.RatingLevels != nil {
		t.Fatalf("不可打分不给星级清单, 实际 %+v", s)
	}

	s, _ = (&Handler{favorite: fakeFav{favoritable: true, rateable: true}}).myState(loggedIn(), api.MediaTypeVoice, 7)
	if s == nil || s.CanRate == nil || !*s.CanRate || s.RatingLevels != nil {
		t.Fatalf("能打分却没给档位 ⇒ canRate=true、省略清单, 实际 %+v", s)
	}
}
