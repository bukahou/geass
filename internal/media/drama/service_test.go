package drama

import (
	"context"
	"testing"

	"github.com/bukahou/geass/internal/media/shared"
)

// stubRepo 只实现 buildEpisodeViews 用到的方法, 其余留空 (编译期由 Repository 接口约束)。
type stubRepo struct {
	Repository
	episodes []*Episode
	err      error
}

func (s stubRepo) ListEpisodesByDramaID(context.Context, int64) ([]*Episode, error) {
	return s.episodes, s.err
}

func newSvc(r Repository) *service {
	return &service{repo: r, urlBuilder: shared.NewURLBuilder("https://cdn.example.com")}
}

var testDrama = &Drama{
	ID: 1, MediaFolder: "/videos/drama_hls/liangjian_/season01/", MediaFormat: "hls", TotalEpisodes: 3,
}

func TestBuildEpisodeViews(t *testing.T) {
	ctx := context.Background()

	t.Run("有子表时带真实标题", func(t *testing.T) {
		svc := newSvc(stubRepo{episodes: []*Episode{
			{EpisodeNum: 1, Title: "违令突围"},
			{EpisodeNum: 2, Title: "独立团重组"},
		}})
		got, err := svc.buildEpisodeViews(ctx, testDrama)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("集数 %d, want 2 (应以子表为准, 不是 total_episodes=3)", len(got))
		}
		if got[0].Title != "违令突围" || got[1].Title != "独立团重组" {
			t.Fatalf("标题丢失: %+v %+v", got[0], got[1])
		}
		want := "https://cdn.example.com/videos/drama_hls/liangjian_/season01/01/index.m3u8"
		if got[0].URL != want {
			t.Fatalf("URL = %q, want %q", got[0].URL, want)
		}
	})

	// 存量剧在 2026-08-23 之前入库时没有子表数据, 新剧也可能先入主表后补分集 ——
	// 这两种情况下播放能力都不该受影响, 只是没有标题。
	t.Run("子表为空时降级为按 total_episodes 生成", func(t *testing.T) {
		svc := newSvc(stubRepo{episodes: nil})
		got, err := svc.buildEpisodeViews(ctx, testDrama)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 {
			t.Fatalf("集数 %d, want 3", len(got))
		}
		for i, v := range got {
			if v.Title != "" {
				t.Fatalf("[%d] 降级时不该有标题, got %q", i, v.Title)
			}
			if v.URL == "" {
				t.Fatalf("[%d] 降级时 URL 不可为空", i)
			}
		}
	})

	t.Run("子表为空且 total_episodes 为 0 时返回空列表", func(t *testing.T) {
		svc := newSvc(stubRepo{episodes: nil})
		got, err := svc.buildEpisodeViews(ctx, &Drama{ID: 9, TotalEpisodes: 0})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("集数未知是「没有分集」, 不是「没有这部剧」: got %v, err %v; want 空列表", got, err)
		}
	})
}

// drama 的剧照命名不带 jp- 前缀 (av 才有) —— 两个资源用同一个 shared helper,
// 差异只由各自的 stillPattern 常量体现, 这里把 drama 那份钉死。
func TestDramaStillPattern(t *testing.T) {
	b := shared.NewURLBuilder("https://cdn.example.com")
	got := b.BuildStillURLs("/videos/drama_hls/liangjian_/season01/", stillPattern, 2)
	want := []string{
		"https://cdn.example.com/videos/drama_hls/liangjian_/season01/stills/1.jpg",
		"https://cdn.example.com/videos/drama_hls/liangjian_/season01/stills/2.jpg",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
