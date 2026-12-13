package favorite

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// writeOnlyService 只实现 Add / Toggle, 记下被调次数。
type writeOnlyService struct {
	Service
	calls *int
}

func (s writeOnlyService) Add(context.Context, binuuid.ID, string, int64) (*StatusResult, error) {
	*s.calls++
	return &StatusResult{IsFavorited: true}, nil
}
func (s writeOnlyService) Toggle(context.Context, binuuid.ID, string, int64) (*StatusResult, error) {
	*s.calls++
	return &StatusResult{IsFavorited: true}, nil
}

// 收藏的写入口缺作品 id (落成 0) 或给负数时一律 400 且不调 service; 正常 id 照常写入 (对照)。
func Test收藏写入_缺作品id被拒(t *testing.T) {
	calls := 0
	api := NewAPI(writeOnlyService{calls: &calls}, nil)
	add := func(id int64) error {
		r := connect.NewRequest(&favoritev1.AddRequest{MediaType: "anime", MediaId: id})
		r.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
		_, err := api.Add(context.Background(), r)
		return err
	}
	toggle := func(id int64) error {
		r := connect.NewRequest(&favoritev1.ToggleRequest{MediaType: "anime", MediaId: id})
		r.Header().Set(MetadataKeyUserID, "00000000-0000-0000-0000-000000000001")
		_, err := api.Toggle(context.Background(), r)
		return err
	}
	for _, id := range []int64{0, -1} {
		if err := add(id); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("Add media_id=%d 应 400, 实际 %v", id, err)
		}
		if err := toggle(id); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("Toggle media_id=%d 应 400, 实际 %v", id, err)
		}
	}
	if calls != 0 {
		t.Fatalf("被拒的请求不该调 service, 实际 %d 次", calls)
	}
	if err := add(7); err != nil || calls != 1 {
		t.Fatalf("对照: 正常 id 应成功, err=%v calls=%d", err, calls)
	}
}
