package favorite

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// ListMarks: 一类的全部收藏与评分 (library 的组合筛选用)。

// capService / capRatings 给出 n 条, 验上限 (⛔ 超了报错而不是截断)。
type capService struct {
	Service
	n int
}

func (c capService) ListIDsOfType(context.Context, binuuid.ID, string) ([]int64, error) {
	if c.n > maxMarksOfType {
		return nil, ErrTooManyMarks
	}
	return make([]int64, c.n), nil
}

type capRatingRepo struct {
	RatingRepository
	n int
}

func (c capRatingRepo) ListRatingsByType(_ context.Context, _ binuuid.ID, _ string, limit int) ([]*Rating, error) {
	out := make([]*Rating, 0, min(c.n, limit))
	for i := 0; i < c.n && i < limit; i++ {
		out = append(out, &Rating{MediaID: int64(i + 1), Stars: 3})
	}
	return out, nil
}

func listMarksReq(user string, mt string) *connect.Request[favoritev1.ListMarksRequest] {
	r := connect.NewRequest(&favoritev1.ListMarksRequest{MediaType: mt})
	if user != "" {
		r.Header().Set(MetadataKeyUserID, user)
	}
	return r
}

func TestListMarks_缺调用者_类型不合法_超过上限(t *testing.T) {
	ctx := context.Background()
	api := NewAPI(capService{n: 1}, NewRatingService(capRatingRepo{n: 1}))
	if _, err := api.ListMarks(ctx, listMarksReq("", mediatype.Voice)); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("缺调用者应 unauthenticated, 实际 %v", err)
	}
	if _, err := api.ListMarks(ctx, listMarksReq(testRatingUser, "nope")); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("类型不在白名单应 invalid_argument, 实际 %v", err)
	}
	// 不可打分但可收藏的类型: 收藏照给, 评分为空、rateable=false, ⛔ 不查评分表
	got, err := NewAPI(capService{n: 2}, NewRatingService(capRatingRepo{})).ListMarks(ctx, listMarksReq(testRatingUser, mediatype.Anime))
	if err != nil || len(got.Msg.GetFavoritedIds()) != 2 || got.Msg.GetRateable() || len(got.Msg.GetRatings()) != 0 {
		t.Fatalf("anime: 应 2 条收藏、不可打分, 实际 %+v %v", got, err)
	}
	if _, err := NewAPI(capService{n: maxMarksOfType + 1}, NewRatingService(capRatingRepo{})).ListMarks(ctx, listMarksReq(testRatingUser, mediatype.Voice)); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("收藏超过上限应 resource_exhausted, 实际 %v", err)
	}
	if _, err := NewAPI(capService{}, NewRatingService(capRatingRepo{n: maxMarksOfType + 1})).ListMarks(ctx, listMarksReq(testRatingUser, mediatype.Voice)); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("评分超过上限应 resource_exhausted, 实际 %v", err)
	}
	ok, err := NewAPI(capService{}, NewRatingService(capRatingRepo{n: maxMarksOfType})).ListMarks(ctx, listMarksReq(testRatingUser, mediatype.Voice))
	if err != nil || len(ok.Msg.GetRatings()) != maxMarksOfType {
		t.Fatalf("恰好上限应全部给出, 实际 %d 条 %v", len(ok.Msg.GetRatings()), err)
	}
}

// 落库: 只给调用者自己、这一类的; 收藏与评分各自独立。
func Test落库_一类全部收藏与评分(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	me := newFavoriteTestUser(t, db)
	other := newFavoriteTestUser(t, db)
	t.Cleanup(func() {
		db.Where("user_id IN ?", []binuuid.ID{me, other}).Delete(&Rating{})
	})
	favs := NewService(NewRepository(db), voiceInfoClient{})
	ratings := NewRatingService(NewRatingRepository(db))
	api := NewAPI(favs, ratings)

	for _, id := range []int64{990801, 990802} {
		if _, err := favs.Add(ctx, me, mediatype.Voice, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := favs.Add(ctx, other, mediatype.Voice, 990803); err != nil {
		t.Fatal(err)
	}
	if _, err := favs.Add(ctx, me, mediatype.Anime, 990804); err != nil {
		t.Fatal(err)
	}
	for id, stars := range map[int64]int32{990802: 2, 990805: 5} {
		if _, err := ratings.SetRating(ctx, me, mediatype.Voice, id, stars); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ratings.SetRating(ctx, other, mediatype.Voice, 990801, 4); err != nil {
		t.Fatal(err)
	}

	got, err := api.ListMarks(ctx, listMarksReq(me.String(), mediatype.Voice))
	if err != nil {
		t.Fatal(err)
	}
	ids := slices.Clone(got.Msg.GetFavoritedIds())
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{990801, 990802}) {
		t.Fatalf("收藏应是 990801/990802 (别人的、别的类型不算), 实际 %v", ids)
	}
	stars := map[int64]int32{}
	for _, r := range got.Msg.GetRatings() {
		stars[r.GetMediaId()] = r.GetStars()
	}
	if len(stars) != 2 || stars[990802] != 2 || stars[990805] != 5 || !got.Msg.GetRateable() {
		t.Fatalf("评分应是 990802=2 / 990805=5 (别人的不算), 实际 %v rateable=%v", stars, got.Msg.GetRateable())
	}
}
