package favorite

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
)

// 能收藏的类型与 favoritable 的判断是同一份; 没带调用者也答 (规则与人无关)。
func Test能收藏的类型_与白名单同一份(t *testing.T) {
	resp, err := (&API{}).ListFavoritableTypes(context.Background(), connect.NewRequest(&favoritev1.ListFavoritableTypesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetMediaTypes()
	if len(got) != len(validMediaTypes) || !slices.IsSorted(got) {
		t.Fatalf("应是白名单里的 %d 类、按名字排好, 实际 %v", len(validMediaTypes), got)
	}
	for _, mt := range got {
		if !IsValidMediaType(mt) {
			t.Errorf("%s 不能收藏, 不该出现", mt)
		}
	}
}
