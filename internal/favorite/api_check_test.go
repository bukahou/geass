package favorite

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/internal/mediatype"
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

// ⭐ 白名单外 (专辑 / 单曲: 收藏不含音乐) ⇒ 照实回答「不可收藏」, ⛔ 不报错、不查库。
//
// 2026-10-20 之前这里回 InvalidArgument: 作品页于是拿不到"能不能收藏",
// 显示了一个点了必报 400 的「收藏」。
func TestCheck_白名单外回答不可收藏而不是报错(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called}, nil)

	for _, mt := range []string{"album", "song"} {
		resp, err := api.Check(context.Background(), checkReq(mt))
		if err != nil {
			t.Fatalf("%s: 不可收藏的类型不该报错: %v", mt, err)
		}
		if resp.Msg.GetFavoritable() || resp.Msg.GetStatus().GetIsFavorited() {
			t.Fatalf("%s: 应是 favoritable=false / is_favorited=false, 实际 %+v", mt, resp.Msg)
		}
	}
	if called {
		t.Fatal("白名单外的类型不可能有收藏, 不该查库")
	}
}

// 阴性对照: 白名单内照常查库, favoritable=true 并带回真实收藏态。
func TestCheck_白名单内照常查询(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called, favorited: true}, nil)

	resp, err := api.Check(context.Background(), checkReq(mediatype.Anime))
	if err != nil {
		t.Fatal(err)
	}
	if !called || !resp.Msg.GetFavoritable() || !resp.Msg.GetStatus().GetIsFavorited() {
		t.Fatalf("动漫应查库并回 favoritable=true / is_favorited=true, 实际 called=%v %+v", called, resp.Msg)
	}
}

// ⭐ 访客 (不带用户头): 只回答「能不能收藏」, ⛔ 不报 unauthenticated、不查库。
// 阴性对照: 白名单外的类型对访客同样回答 false (规则只有一处)。
func TestCheck_访客只回答能不能收藏(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called, favorited: true}, nil)

	req := connect.NewRequest(&favoritev1.CheckRequest{MediaType: mediatype.Anime, MediaId: 7})
	resp, err := api.Check(context.Background(), req)
	if err != nil {
		t.Fatalf("访客问能不能收藏不该报错: %v", err)
	}
	if !resp.Msg.GetFavoritable() || resp.Msg.GetStatus() != nil {
		t.Fatalf("访客应得 favoritable=true 且无 status, 实际 %+v", resp.Msg)
	}
	if called {
		t.Fatal("访客没有收藏, 不该查库")
	}

	resp, err = api.Check(context.Background(), connect.NewRequest(&favoritev1.CheckRequest{MediaType: "album", MediaId: 7}))
	if err != nil || resp.Msg.GetFavoritable() {
		t.Fatalf("专辑对访客也不可收藏, 实际 %+v err=%v", resp.Msg, err)
	}
}

// ⭐ 音声可收藏 (单位是单集: 一个 voice id), 与其它可收藏类型同一条路: 查库并带回收藏态。
func TestCheck_音声可收藏(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called, favorited: true}, nil)

	resp, err := api.Check(context.Background(), checkReq("voice"))
	if err != nil {
		t.Fatal(err)
	}
	if !called || !resp.Msg.GetFavoritable() || !resp.Msg.GetStatus().GetIsFavorited() {
		t.Fatalf("音声应查库并回 favoritable=true / is_favorited=true, 实际 called=%v %+v", called, resp.Msg)
	}
}

// 带了头但值不合法: 仍按 unauthenticated 拒绝 —— 「访客」只指没有头, ⛔ 不把坏头当访客放行。
func TestCheck_坏用户头仍拒绝(t *testing.T) {
	called := false
	api := NewAPI(checkOnlyService{called: &called}, nil)
	req := connect.NewRequest(&favoritev1.CheckRequest{MediaType: mediatype.Anime, MediaId: 7})
	req.Header().Set(MetadataKeyUserID, "not-a-uuid")
	if _, err := api.Check(context.Background(), req); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("坏用户头应是 unauthenticated, 实际 %v", err)
	}
}
