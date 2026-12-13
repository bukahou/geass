package library

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// noCallSvc 任何方法被调到都 panic (嵌入的 Service 为 nil): 访客的查询不该进业务层。
type noCallSvc struct{ Service }

// ⭐ 访客 (不带用户头): 只回答「这个类型能不能追」, ⛔ 不报 unauthenticated、不查库。
// 阴性对照: 不可追的类型对访客同样回答 false —— 规则只在 IsFollowable 一处。
func TestCheckFollows_访客只回答能不能追(t *testing.T) {
	api := NewLibraryAPI(noCallSvc{}, nil)
	for mt, want := range map[string]bool{"anime": true, "movie": false} {
		resp, err := api.CheckFollows(context.Background(), connect.NewRequest(&libraryv1.CheckFollowsRequest{MediaType: mt, MediaIds: []int64{1}}))
		if err != nil {
			t.Fatalf("%s: 访客问能不能追不该报错: %v", mt, err)
		}
		if resp.Msg.GetFollowable() != want || len(resp.Msg.GetFollowedIds()) != 0 {
			t.Fatalf("%s: 应得 followable=%v 且无已追, 实际 %+v", mt, want, resp.Msg)
		}
	}
}

// ⭐ 登录用户问不可追的类型 (音声 / 单曲 / 专辑 / 电影): 照实回答 followable=false, ⛔ 不报错、不查库 ——
// 与访客同一个答案, 与 favorite.Check 的 favoritable 同一个模式。
// (音声 / 单曲不在本服务的类型白名单里, 以前在这里回 InvalidArgument: 作品页拿不到「能不能追」, 网关记降级。)
// 阳性对照: 可追的类型照常查库并带回已追的 id。
func TestCheckFollows_登录用户问不可追类型回答false(t *testing.T) {
	api := NewLibraryAPI(noCallSvc{}, nil)
	for _, mt := range []string{"voice", "song", "album", "movie"} {
		req := connect.NewRequest(&libraryv1.CheckFollowsRequest{MediaType: mt, MediaIds: []int64{1}})
		req.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
		resp, err := api.CheckFollows(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: 不可追的类型不该报错, 实际 %v", mt, err)
		}
		if resp.Msg.GetFollowable() || len(resp.Msg.GetFollowedIds()) != 0 {
			t.Fatalf("%s: 应得 followable=false 且无已追, 实际 %+v", mt, resp.Msg)
		}
	}

	api = NewLibraryAPI(followedSvc{ids: []int64{1}}, nil)
	req := connect.NewRequest(&libraryv1.CheckFollowsRequest{MediaType: "anime", MediaIds: []int64{1, 2}})
	req.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
	resp, err := api.CheckFollows(context.Background(), req)
	if err != nil || !resp.Msg.GetFollowable() || len(resp.Msg.GetFollowedIds()) != 1 {
		t.Fatalf("动漫应查库并带回已追的 1, 实际 %+v err=%v", resp, err)
	}
}

// followedSvc 的 CheckFollows 固定返回给定 id。
type followedSvc struct {
	Service
	ids []int64
}

func (s followedSvc) CheckFollows(context.Context, binuuid.ID, string, []int64) ([]int64, error) {
	return s.ids, nil
}
