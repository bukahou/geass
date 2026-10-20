package favorite

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// checkOnlyService 只实现 Check; 记下有没有被调到 (白名单外的类型不该查库)。
type checkOnlyService struct {
	Service
	called    *bool
	favorited bool
}

func (s checkOnlyService) Check(context.Context, binuuid.ID, string, int64) (*StatusResult, error) {
	*s.called = true
	return &StatusResult{IsFavorited: s.favorited}, nil
}

func checkReq(mediaType string) *connect.Request[favoritev1.CheckRequest] {
	req := connect.NewRequest(&favoritev1.CheckRequest{MediaType: mediaType, MediaId: 7})
	req.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
	return req
}

// ⭐ 白名单外 (音声) ⇒ 照实回答「不可收藏」, ⛔ 不报错、不查库。
//
// 2026-10-20 之前这里回 InvalidArgument: 作品页于是拿不到"能不能收藏",
// 音声页显示了一个点了必报 400 的「收藏」。
func TestCheck_白名单外回答不可收藏而不是报错(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called})

	resp, err := api.Check(context.Background(), checkReq("voice"))
	if err != nil {
		t.Fatalf("不可收藏的类型不该报错: %v", err)
	}
	if resp.Msg.GetFavoritable() || resp.Msg.GetStatus().GetIsFavorited() {
		t.Fatalf("音声应是 favoritable=false / is_favorited=false, 实际 %+v", resp.Msg)
	}
	if called {
		t.Fatal("白名单外的类型不可能有收藏, 不该查库")
	}
}

// 阴性对照: 白名单内照常查库, favoritable=true 并带回真实收藏态。
func TestCheck_白名单内照常查询(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called, favorited: true})

	resp, err := api.Check(context.Background(), checkReq(MediaTypeAnime))
	if err != nil {
		t.Fatal(err)
	}
	if !called || !resp.Msg.GetFavoritable() || !resp.Msg.GetStatus().GetIsFavorited() {
		t.Fatalf("动漫应查库并回 favoritable=true / is_favorited=true, 实际 called=%v %+v", called, resp.Msg)
	}
}
