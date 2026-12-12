package detail

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// fakeFav 只实现 Check: 「能不能收藏」由它说了算 (模拟 favorite 的白名单)。
type fakeFav struct {
	favoritev1connect.FavoriteServiceClient // 嵌入: 未覆盖的方法被调到就 panic
	favoritable                             bool
	favorited                               bool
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
