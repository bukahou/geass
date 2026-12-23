package library

import (
	"context"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// dramaDown 剧集的最新集数取不到, 动画正常。
type dramaDown struct{ fakeEpisodes }

func (f dramaDown) LatestEpisodes(ctx context.Context, mt string, ids []int64) (map[int64]MediaMeta, error) {
	if mt == "drama" {
		return nil, errors.New("media 挂了")
	}
	return f.fakeEpisodes.LatestEpisodes(ctx, mt, ids)
}

type favoritesDown struct{ err error }

func (f favoritesDown) ListFavorites(context.Context, int) ([]MediaRef, error) { return nil, f.err }

func callAs[T any](user binuuid.ID, msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	r.Header().Set(MetadataKeyUserID, user.String())
	return r
}

// 「更新了」有一类没取到: 其余照给, 并说明是哪一类; 都取到时不说 (对照)。
func Test更新_没取到的类型要告诉调用方(t *testing.T) {
	repo := newRepo()
	repo.follows = []*Follow{{MediaType: "anime", MediaID: 1}, {MediaType: "drama", MediaID: 2}}
	eps := fakeEpisodes{m: map[string]map[int64]int32{"anime": {1: 8}, "drama": {2: 5}}}
	for _, c := range []struct {
		episodes EpisodeSource
		items    int
		failed   []string
	}{{dramaDown{eps}, 1, []string{"drama"}}, {eps, 2, nil}} {
		api := NewLibraryAPI(NewLibraryService(repo, c.episodes, fakeWatched{}, nil), nil)
		r, err := api.ListFollowUpdates(context.Background(), callAs(uid(t), &libraryv1.ListFollowUpdatesRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Msg.GetItems()) != c.items || !slices.Equal(r.Msg.GetFailedMediaTypes(), c.failed) {
			t.Errorf("应有 %d 条、没取到 %v, 实际 %d 条、%v", c.items, c.failed, len(r.Msg.GetItems()), r.Msg.GetFailedMediaTypes())
		}
	}
}

// 片单列表: 内置片单没算出来要说明是哪个; 没装收藏来源 (这里没有这个片单)、只看音乐歌单 (本来就不列内置片单) 都不算。
func Test片单列表_没算出来的内置片单要告诉调用方(t *testing.T) {
	down := favoritesDown{err: errors.New("收藏服务挂了")}
	for _, c := range []struct {
		name   string
		favs   FavoriteSource
		domain string
		failed []string
	}{
		{"收藏取不到", down, "", []string{AutoFavorites}},
		{"收藏取不到 (视频)", down, DomainVideo, []string{AutoFavorites}},
		{"收藏取不到 (音乐)", down, DomainMusic, nil},
		{"取到了", favoritesDown{}, "", nil},
		{"没有收藏来源", nil, "", nil},
	} {
		api := NewLibraryAPI(NewLibraryService(newRepo(), nil, nil, c.favs), nil)
		r, err := api.ListCollections(context.Background(), callAs(uid(t), &libraryv1.ListCollectionsRequest{Domain: c.domain}))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Equal(r.Msg.GetFailedAutoKeys(), c.failed) {
			t.Errorf("%s: 没算出来的应为 %v, 实际 %v", c.name, c.failed, r.Msg.GetFailedAutoKeys())
		}
	}
}

// updatesIn / collectionsIn 只看列出来的那些 (不关心哪些没取到的测试用)。
func updatesIn(r FollowUpdates, err error) ([]FollowUpdate, error)        { return r.Items, err }
func collectionsIn(r CollectionList, err error) ([]CollectionView, error) { return r.Items, err }
