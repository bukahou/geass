package cardmeta

import (
	"testing"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
)

// 逐类型取哪几项由 mediaclient 与网关的表驱动测试按两条路径各钉一遍; 这里只钉本包自己的约定。

// nil 输入不崩, 也不凭空给出「未完结」—— 下游返回的切片里可能有 nil 元素。
func Test副标题_nil输入是全零值(t *testing.T) {
	cases := map[string]Meta{
		"anime":     Anime(nil),
		"drama":     Drama(nil),
		"movie":     Movie(nil),
		"av":        AV(nil),
		"ura_anime": UraAnime(nil),
		"threed":    Threed(nil),
		"clip":      Clip(nil),
	}
	for name, m := range cases {
		if m != (Meta{}) {
			t.Errorf("%s: nil 输入应得零值, 实际 %+v", name, m)
		}
	}
}

// IsCompleted 用 nil 表示「该类型不给」, false 表示「连载中」—— 两者必须分得开。
func Test副标题_是否完结区分不给与连载中(t *testing.T) {
	if m := Anime(&animev1.Anime{IsCompleted: false}); m.IsCompleted == nil || *m.IsCompleted {
		t.Fatalf("连载中的动画应给出 false, 实际 %v", m.IsCompleted)
	}
	if m := Drama(&dramav1.Drama{IsCompleted: true}); m.IsCompleted == nil || !*m.IsCompleted {
		t.Fatalf("完结的剧集应给出 true, 实际 %v", m.IsCompleted)
	}
	if m := Movie(&moviev1.Movie{Runtime: 100}); m.IsCompleted != nil {
		t.Fatalf("电影不给是否完结, 实际 %v", *m.IsCompleted)
	}
}
