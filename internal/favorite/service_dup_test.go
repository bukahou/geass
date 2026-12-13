package favorite

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// racingRepo 模拟并发收藏: 查的时候还没有, 写的时候撞上另一个请求刚写进的行 (唯一键冲突)。
type racingRepo struct{ Repository }

func (racingRepo) GetByUserAndMedia(context.Context, binuuid.ID, string, int64) (*Favorite, error) {
	return nil, nil
}
func (racingRepo) Insert(context.Context, *Favorite) error { return gorm.ErrDuplicatedKey }

// 并发重复收藏撞唯一键: 与「已经收藏」同一结果 (成功且说明没有改动 / 切换后是已收藏), ⛔ 不是 500。
func Test收藏_并发撞唯一键按已收藏处理(t *testing.T) {
	svc := NewService(racingRepo{}, nil)
	ctx := context.Background()
	user, _ := binuuid.New()

	if st, err := svc.Add(ctx, user, "anime", 1); err != nil || st == nil || !st.IsFavorited || !st.Unchanged {
		t.Fatalf("Add 撞唯一键应视为已收藏且没有改动, 实际 %+v err=%v", st, err)
	}
	st, err := svc.Toggle(ctx, user, "anime", 1)
	if err != nil || st == nil || !st.IsFavorited {
		t.Fatalf("Toggle 撞唯一键应视为已收藏, 实际 %+v err=%v", st, err)
	}

	api := NewAPI(svc, nil)
	req := connect.NewRequest(&favoritev1.AddRequest{MediaType: "anime", MediaId: 1})
	req.Header().Set(MetadataKeyUserID, user.String())
	if resp, err := api.Add(ctx, req); err != nil || !resp.Msg.GetAlreadyFavorited() {
		t.Fatalf("接口应成功且 already_favorited=true, 实际 %v", err)
	}
}
