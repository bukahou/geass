package favorite

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/internal/mediatype"
)

// 评分档位: MinStars–MaxStars 每星一档、从低到高; 「不再推荐」恰好是 1–2 星 (低于 recommendMinStars)。
// library 的推荐规则与网关作品页的星级说明都读这一份 —— 门槛一变两边一起变。
func TestRatingLevels_每星一档_1到2星不再推荐(t *testing.T) {
	levels := RatingLevels()
	if len(levels) != MaxStars-MinStars+1 {
		t.Fatalf("应 %d 档, 实际 %d", MaxStars-MinStars+1, len(levels))
	}
	for i, l := range levels {
		if l.Stars != int32(MinStars+i) {
			t.Fatalf("第 %d 档应是 %d 星, 实际 %+v", i, MinStars+i, l)
		}
		if want := l.Stars <= 2; l.NotRecommended != want {
			t.Errorf("%d 星: 不再推荐应 %v, 实际 %v", l.Stars, want, l.NotRecommended)
		}
	}
}

// CheckRatings (访客与登录都给, 与人无关) 与 ListMarks 带同一份档位; 不可打分的类型为空。
func TestRatingLevels_两个出口同一份(t *testing.T) {
	want := RatingLevels()
	same := func(name string, got []*favoritev1.RatingLevel) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: 应 %d 档, 实际 %v", name, len(want), got)
		}
		for i, l := range got {
			if l.GetStars() != want[i].Stars || l.GetNotRecommended() != want[i].NotRecommended {
				t.Fatalf("%s: 第 %d 档应 %+v, 实际 %v", name, i, want[i], l)
			}
		}
	}
	api := NewAPI(capService{}, NewRatingService(capRatingRepo{}))
	ctx := context.Background()

	guest, err := api.CheckRatings(ctx, connect.NewRequest(&favoritev1.CheckRatingsRequest{MediaType: mediatype.Voice, MediaIds: []int64{1}}))
	if err != nil {
		t.Fatal(err)
	}
	same("访客 CheckRatings", guest.Msg.GetLevels())

	authed, err := NewAPI(nil, NewRatingService(newMemRatingRepo())).CheckRatings(ctx, withUser(&favoritev1.CheckRatingsRequest{MediaType: mediatype.Voice, MediaIds: []int64{1}}))
	if err != nil {
		t.Fatal(err)
	}
	same("登录 CheckRatings", authed.Msg.GetLevels())

	marks, err := api.ListMarks(ctx, listMarksReq(testRatingUser, mediatype.Voice))
	if err != nil {
		t.Fatal(err)
	}
	same("ListMarks", marks.Msg.GetLevels())

	anime, err := api.CheckRatings(ctx, withUser(&favoritev1.CheckRatingsRequest{MediaType: mediatype.Anime, MediaIds: []int64{1}}))
	if err != nil || anime.Msg.GetRateable() || len(anime.Msg.GetLevels()) != 0 {
		t.Fatalf("不可打分的类型不给档位, 实际 %+v err=%v", anime, err)
	}
	animeMarks, err := api.ListMarks(ctx, listMarksReq(testRatingUser, mediatype.Anime))
	if err != nil || len(animeMarks.Msg.GetLevels()) != 0 {
		t.Fatalf("不可打分的类型 ListMarks 不给档位, 实际 %+v err=%v", animeMarks, err)
	}
}
