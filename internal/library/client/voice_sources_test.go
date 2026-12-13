package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
)

// fakeMarks 原样回一份 ListMarksResponse。
type fakeMarks struct {
	favoritev1connect.UnimplementedFavoriteServiceHandler
	resp *favoritev1.ListMarksResponse
}

func (f fakeMarks) ListMarks(context.Context, *connect.Request[favoritev1.ListMarksRequest]) (*connect.Response[favoritev1.ListMarksResponse], error) {
	return connect.NewResponse(f.resp), nil
}

func marksClient(t *testing.T, resp *favoritev1.ListMarksResponse) *VoiceMarkClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(favoritev1connect.NewFavoriteServiceHandler(fakeMarks{resp: resp}))
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true) // 客户端是 h2c
	srv.Start()
	t.Cleanup(srv.Close)
	return NewVoiceMarkClient(srv.URL)
}

// 「不再推荐」的档位原样取自 favorite 的 levels (⛔ library 不写门槛); 能打分却没给档位 ⇒ 报错, 不当成「哪档都推荐」。
func TestListVoiceMarks_不再推荐的档位取自favorite(t *testing.T) {
	levels := []*favoritev1.RatingLevel{{Stars: 1, NotRecommended: true}, {Stars: 2, NotRecommended: true}, {Stars: 3}, {Stars: 4}, {Stars: 5}}
	c := marksClient(t, &favoritev1.ListMarksResponse{Rateable: true, Levels: levels,
		FavoritedIds: []int64{7}, Ratings: []*favoritev1.MediaRating{{MediaId: 7, Stars: 2}, {MediaId: 8, Stars: 3}}})
	m, err := c.ListVoiceMarks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.NotRecommendedStars) != 2 || !m.NotRecommendedStars[1] || !m.NotRecommendedStars[2] || m.NotRecommendedStars[3] {
		t.Fatalf("不再推荐应正是 favorite 标的 1、2 星, 实际 %v", m.NotRecommendedStars)
	}
	if m.Stars[7] != 2 || m.Stars[8] != 3 || !m.Favorited[7] {
		t.Fatalf("评分与收藏应原样, 实际 %+v", m)
	}

	// favorite 换一组档位 (只有 1 星不推荐), library 跟着变
	only1 := marksClient(t, &favoritev1.ListMarksResponse{Rateable: true, Levels: []*favoritev1.RatingLevel{{Stars: 1, NotRecommended: true}, {Stars: 2}}})
	if m, err := only1.ListVoiceMarks(context.Background()); err != nil || len(m.NotRecommendedStars) != 1 || !m.NotRecommendedStars[1] {
		t.Fatalf("应只有 1 星不推荐, 实际 %v err=%v", m.NotRecommendedStars, err)
	}

	broken := marksClient(t, &favoritev1.ListMarksResponse{Rateable: true})
	if _, err := broken.ListVoiceMarks(context.Background()); !errors.Is(err, errVoiceNoRatingLevels) {
		t.Fatalf("能打分却没给档位应报错, 实际 %v", err)
	}
	// 对照: 不能打分时没有档位是正常的
	if _, err := marksClient(t, &favoritev1.ListMarksResponse{}).ListVoiceMarks(context.Background()); err != nil {
		t.Fatalf("不可打分时没有档位不该报错, 实际 %v", err)
	}
}
