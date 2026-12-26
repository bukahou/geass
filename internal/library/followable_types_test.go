package library

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// 能追的类型与 followable 的判断是同一份; 没带调用者也答 (规则与人无关)。
func Test能追的类型_与规则同一份(t *testing.T) {
	resp, err := (&API{}).ListFollowableTypes(context.Background(), connect.NewRequest(&libraryv1.ListFollowableTypesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetMediaTypes()
	if len(got) != len(followableTypes) {
		t.Fatalf("应是能追的 %d 类, 实际 %v", len(followableTypes), got)
	}
	for _, mt := range got {
		if !IsFollowable(mt) {
			t.Errorf("%s 不能追, 不该出现", mt)
		}
	}
}
