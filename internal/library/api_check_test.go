package library

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// noCallSvc 任何方法被调到都 panic (嵌入的 Service 为 nil): 访客的查询不该进业务层。
type noCallSvc struct{ Service }

// ⭐ 访客 (不带用户头): 只回答「这个类型能不能追」, ⛔ 不报 unauthenticated、不查库。
// 阴性对照: 不可追的类型对访客同样回答 false —— 规则只在 IsFollowable 一处。
func TestCheckFollows_访客只回答能不能追(t *testing.T) {
	api := NewLibraryAPI(noCallSvc{})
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
