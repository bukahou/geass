package shared

import (
	"testing"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ 电影 / 剧集的卡片带横版剧照; 没有就省略 (⛔ 不发空串, 客户端据「有没有」决定横版卡怎么画)。
func Test卡片_电影剧集带横版剧照_没有就省略(t *testing.T) {
	m := CardFromMovie(&moviev1.Movie{Id: 1, TitleCn: "教父", BackdropUrl: "https://cdn/m/b.jpg"})
	if m.BackdropUrl == nil || *m.BackdropUrl != "https://cdn/m/b.jpg" {
		t.Fatalf("电影应带横版剧照, 实际 %v", m.BackdropUrl)
	}
	d := CardFromDrama(&dramav1.Drama{Id: 2, TitleCn: "亮剑", BackdropUrl: "https://cdn/d/b.jpg"})
	if d.BackdropUrl == nil {
		t.Fatal("剧集应带横版剧照")
	}
	if CardFromMovie(&moviev1.Movie{Id: 3, TitleCn: "x"}).BackdropUrl != nil {
		t.Fatal("没有横版剧照时应省略")
	}
}

// ⭐ 「我的」里的卡 (history / favorite 的补全) 与浏览卡片同一套: 标题、封面、横版剧照都透传,
// mediaId 用调用方给的 (关系表里的 media_id)。两个下游的 MediaInfo 是不同类型, 都要能用。
func Test卡片_我的里的卡带横版剧照(t *testing.T) {
	h := CardFromHistoryInfo(api.MediaTypeMovie, 30046, &historyv1.MediaInfo{Title: "教父", CoverUrl: "c", BackdropUrl: "b"})
	if h.MediaId != 30046 || h.Title != "教父" || h.CoverUrl != "c" || h.BackdropUrl == nil || *h.BackdropUrl != "b" {
		t.Fatalf("history 补全的卡不对: %+v", h)
	}
	f := CardFromFavoriteInfo(api.MediaTypeAnime, 10, &favoritev1.MediaInfo{Title: "葬送的芙莉莲", CoverUrl: "c"})
	if f.BackdropUrl != nil {
		t.Fatalf("没有横版剧照时应省略, 实际 %q", *f.BackdropUrl)
	}
}

// 标题回落在 mediatitle 一处: 浏览卡片里动画有中文名取中文名。
func Test卡片_动画标题中文优先(t *testing.T) {
	if got := CardFromAnime(&animev1.Anime{TitleCn: "葬送的芙莉莲", TitleJp: "葬送のフリーレン"}).Title; got != "葬送的芙莉莲" {
		t.Fatalf("应取中文名, 实际 %q", got)
	}
}
