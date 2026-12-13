package favorite

import (
	"context"
	"strconv"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// memRepo 内存版收藏表: 只实现 Add / Remove 用到的三个方法, 并记下写入次数。
type memRepo struct {
	Repository
	rows    map[string]bool
	inserts int
}

func newMemRepo() *memRepo { return &memRepo{rows: map[string]bool{}} }

func favKey(mediaType string, mediaID int64) string {
	return mediaType + ":" + strconv.FormatInt(mediaID, 10)
}

func (m *memRepo) GetByUserAndMedia(_ context.Context, _ binuuid.ID, mediaType string, mediaID int64) (*Favorite, error) {
	if m.rows[favKey(mediaType, mediaID)] {
		return &Favorite{MediaType: mediaType, MediaID: mediaID}, nil
	}
	return nil, nil
}

func (m *memRepo) Insert(_ context.Context, f *Favorite) error {
	m.inserts++
	m.rows[favKey(f.MediaType, f.MediaID)] = true
	return nil
}

func (m *memRepo) Delete(_ context.Context, _ binuuid.ID, mediaType string, mediaID int64) (int64, error) {
	k := favKey(mediaType, mediaID)
	if !m.rows[k] {
		return 0, nil
	}
	delete(m.rows, k)
	return 1, nil
}

// 重复收藏 / 取消本来就没有的收藏: 服务直接回成功 (结果状态已经达成), ⛔ 不报 AlreadyExists / NotFound;
// 「这次有没有改动」由响应里的布尔字段说明。首次收藏 / 首次取消是对照: 布尔字段为 false。
func Test收藏_重复操作直接成功并说明没有改动(t *testing.T) {
	repo := newMemRepo()
	api := NewAPI(NewService(repo, nil), nil)
	user, _ := binuuid.New()
	ctx := context.Background()

	add := func() (*favoritev1.AddResponse, error) {
		r := connect.NewRequest(&favoritev1.AddRequest{MediaType: "anime", MediaId: 7})
		r.Header().Set(MetadataKeyUserID, user.String())
		resp, err := api.Add(ctx, r)
		if err != nil {
			return nil, err
		}
		return resp.Msg, nil
	}
	remove := func() (*favoritev1.RemoveResponse, error) {
		r := connect.NewRequest(&favoritev1.RemoveRequest{MediaType: "anime", MediaId: 7})
		r.Header().Set(MetadataKeyUserID, user.String())
		resp, err := api.Remove(ctx, r)
		if err != nil {
			return nil, err
		}
		return resp.Msg, nil
	}

	first, err := add()
	if err != nil || first.GetAlreadyFavorited() || !first.GetStatus().GetIsFavorited() {
		t.Fatalf("首次收藏: 应成功且 already_favorited=false, 实际 %+v err=%v", first, err)
	}
	again, err := add()
	if err != nil {
		t.Fatalf("重复收藏应直接成功, 实际 %v (code=%v)", err, connect.CodeOf(err))
	}
	if !again.GetAlreadyFavorited() || !again.GetStatus().GetIsFavorited() {
		t.Fatalf("重复收藏: already_favorited 应为 true 且仍是已收藏, 实际 %+v", again)
	}
	if repo.inserts != 1 {
		t.Fatalf("重复收藏不该再写库, 实际写了 %d 次", repo.inserts)
	}

	gone, err := remove()
	if err != nil || gone.GetNotFavorited() || gone.GetStatus().GetIsFavorited() {
		t.Fatalf("首次取消: 应成功且 not_favorited=false, 实际 %+v err=%v", gone, err)
	}
	goneAgain, err := remove()
	if err != nil {
		t.Fatalf("取消本来就没有的收藏应直接成功, 实际 %v (code=%v)", err, connect.CodeOf(err))
	}
	if !goneAgain.GetNotFavorited() || goneAgain.GetStatus().GetIsFavorited() {
		t.Fatalf("重复取消: not_favorited 应为 true 且仍是未收藏, 实际 %+v", goneAgain)
	}
}
