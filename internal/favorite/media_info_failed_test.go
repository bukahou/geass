package favorite

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

type listOnlyRepo struct {
	Repository
	rows []*Favorite
}

func (r listOnlyRepo) ListByUserID(context.Context, binuuid.ID, []string, *listposition.Row, int, int) ([]*Favorite, int64, error) {
	return r.rows, int64(len(r.rows)), nil
}

// animeOnlyMedia 动画只剩 1 号 (其余已从片库删掉), 剧集整类取不到, 电影这一类已经没有对应的服务。
type animeOnlyMedia struct{}

func (animeOnlyMedia) BatchGetByType(_ context.Context, mt string, _ []int64) (map[int64]*client.MediaInfo, error) {
	switch mt {
	case "anime":
		return map[int64]*client.MediaInfo{1: {ID: 1, MediaType: mt, Title: "T"}}, nil
	case "movie":
		return nil, client.ErrUnsupportedMediaType
	}
	return nil, errors.New("media 挂了")
}

// 收藏列表照常返回, 但说清每一条为什么没有作品信息: 没取到 / 作品已经不在库里。
func Test收藏列表_没取到与已删分开(t *testing.T) {
	user, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	repo := listOnlyRepo{rows: []*Favorite{
		{UserID: user, MediaType: "anime", MediaID: 1},
		{UserID: user, MediaType: "anime", MediaID: 2},
		{UserID: user, MediaType: "drama", MediaID: 3},
		{UserID: user, MediaType: "movie", MediaID: 4},
	}}
	req := connect.NewRequest(&favoritev1.ListRequest{})
	req.Header().Set(MetadataKeyUserID, user.String())
	resp, err := NewAPI(NewService(repo, animeOnlyMedia{}), nil).List(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ info, failed bool }{{true, false}, {false, false}, {false, true}, {false, false}}
	for i, it := range resp.Msg.GetPage().GetItems() {
		if (it.GetMediaInfo() != nil) != want[i].info || it.GetMediaInfoFailed() != want[i].failed {
			t.Errorf("%s/%d: 应为 有信息=%v 没取到=%v, 实际 %v / %v", it.GetMediaType(), it.GetMediaId(), want[i].info, want[i].failed, it.GetMediaInfo() != nil, it.GetMediaInfoFailed())
		}
	}
}
