package me

import (
	"context"
	"errors"
	"math"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 打分: 契约枚举翻成下游写法后原样交给 favorite, 星数不在网关判 (规则在 favorite)。
// 幂等: 下游回 unchanged (同一分数重复设) 时同样 204。
func Test评分_打分交给下游且幂等(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	for _, noop := range []bool{false, true} {
		fav := &fakeFavorite{noop: noop}
		h := &Handler{favorite: fav}
		resp, err := h.SetRating(ctx, api.SetRatingRequestObject{
			MediaType: api.MediaTypeVoice, Id: 7, Body: &api.RatingInput{Stars: 4}})
		if err != nil {
			t.Fatalf("noop=%v: 打分应成功, 实际 %v", noop, err)
		}
		if _, ok := resp.(api.SetRating204Response); !ok {
			t.Fatalf("noop=%v: 应回 204, 实际 %T", noop, resp)
		}
		got := fav.setRating
		if got == nil || got.GetMediaType() != "voice" || got.GetMediaId() != 7 || got.GetStars() != 4 {
			t.Fatalf("noop=%v: 下游应收到 voice/7/4 星, 实际 %+v", noop, got)
		}
	}
}

// 星数范围与可打分类型是 favorite 的规则: 网关【不另判】, 0 / 6 照样交给下游, 下游的 invalid_argument 原样透出 (400)。
// 阳性对照: 若网关自己拦了 0 星, fav.setRating 会是 nil。
func Test评分_范围由下游判_拒绝原样透出(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	for _, stars := range []int{0, 6} {
		fav := &fakeFavorite{rateErr: connect.NewError(connect.CodeInvalidArgument, errors.New("评分必须是 1–5 的整数"))}
		h := &Handler{favorite: fav}
		_, err := h.SetRating(ctx, api.SetRatingRequestObject{
			MediaType: api.MediaTypeVoice, Id: 7, Body: &api.RatingInput{Stars: stars}})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("%d 星: 应透出 invalid_argument, 实际 %v", stars, err)
		}
		if fav.setRating == nil || fav.setRating.GetStars() != int32(stars) {
			t.Fatalf("%d 星: 应原样交给下游判, 实际 %+v", stars, fav.setRating)
		}
	}
}

// 超出 int32 的星数: 截断后可能恰好落进 1–5 (2^32+4 → 4), 必须在转换前挡掉, 且不调下游。
func Test评分_超出int32的星数在转换前拒绝(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	fav := &fakeFavorite{}
	h := &Handler{favorite: fav}
	_, err := h.SetRating(ctx, api.SetRatingRequestObject{
		MediaType: api.MediaTypeVoice, Id: 7, Body: &api.RatingInput{Stars: math.MaxUint32 + 5}})
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("超出 int32 应 400, 实际 %v", err)
	}
	if fav.setRating != nil {
		t.Fatalf("被拒时不该调下游, 实际收到 %+v", fav.setRating)
	}
}

// 私密类型 (voice) 打分走成人门禁: 访客 401、登录无权限 403, 都不调下游; 有权限才调。
// 清掉评分与取消收藏相同, 不要求 content:adult (只删调用者自己的记录)。
func Test评分_私密类型门禁(t *testing.T) {
	cases := []struct {
		name string
		ctx  context.Context
		want connect.Code
	}{
		{"访客", context.Background(), connect.CodeUnauthenticated},
		{"登录无权限", shared.WithPermissionSet(context.Background()), connect.CodePermissionDenied},
	}
	for _, c := range cases {
		fav := &fakeFavorite{}
		h := &Handler{favorite: fav}
		_, err := h.SetRating(c.ctx, api.SetRatingRequestObject{
			MediaType: api.MediaTypeVoice, Id: 7, Body: &api.RatingInput{Stars: 3}})
		if connect.CodeOf(err) != c.want {
			t.Errorf("%s: 打分应 %s, 实际 %v", c.name, c.want, err)
		}
		if fav.setRating != nil {
			t.Errorf("%s: 被拒时不该调下游", c.name)
		}
	}

	fav := &fakeFavorite{}
	h := &Handler{favorite: fav}
	if _, err := h.ClearRating(shared.WithPermissionSet(context.Background()), api.ClearRatingRequestObject{
		MediaType: api.MediaTypeVoice, Id: 7}); err != nil {
		t.Fatalf("清掉评分不要求 content:adult, 实际 %v", err)
	}
	if fav.clearRating == nil || fav.clearRating.GetMediaType() != "voice" || fav.clearRating.GetMediaId() != 7 {
		t.Fatalf("清掉评分应调到下游 voice/7, 实际 %+v", fav.clearRating)
	}
}

// 清掉评分幂等: 下游回 not_rated (本来没打分) 时同样 204。
func Test评分_清掉幂等(t *testing.T) {
	fav := &fakeFavorite{noop: true}
	h := &Handler{favorite: fav}
	resp, err := h.ClearRating(context.Background(), api.ClearRatingRequestObject{MediaType: api.MediaTypeVoice, Id: 7})
	if err != nil {
		t.Fatalf("没打分时清掉也应成功, 实际 %v", err)
	}
	if _, ok := resp.(api.ClearRating204Response); !ok {
		t.Fatalf("应回 204, 实际 %T", resp)
	}
}

// 缺请求体 ⇒ 400 且不调下游 (⛔ 不按零值 0 星写)。
func Test评分_缺请求体(t *testing.T) {
	fav := &fakeFavorite{}
	h := &Handler{favorite: fav}
	_, err := h.SetRating(shared.WithPermissionSet(context.Background(), shared.PermContentAdult),
		api.SetRatingRequestObject{MediaType: api.MediaTypeVoice, Id: 7})
	if connect.CodeOf(err) != connect.CodeInvalidArgument || fav.setRating != nil {
		t.Fatalf("缺请求体应 400 且不调下游, 实际 err=%v 下游=%+v", err, fav.setRating)
	}
}
