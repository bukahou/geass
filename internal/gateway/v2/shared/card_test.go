package shared

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	albumv1 "github.com/bukahou/geass/gen/media/album/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ 本文件钉的是 MediaCard 契约里那几条"没有值就省略"的规则。
//
// 为什么值得单独测: 契约写的是 omitempty, 而 Go 侧靠指针为 nil 实现。
// 一旦有人把 *int 改成 int, 编译照过、字段照发, 客户端会看到
// `"rating": 0` 并显示成"评分 0 分" —— 没有任何症状提示这里错了。

func TestCard_零值字段必须省略而不是发_0(t *testing.T) {
	c := CardFromAnime(&animev1.Anime{
		Id: 1, TitleCn: "测试", CoverUrl: "https://x/c.jpg",
		// rating / total_episodes / release_date 全部留空
	})
	if c.Rating != nil {
		t.Errorf("⛔ rating 为 0 时必须省略, 否则客户端会显示成「评分 0 分」; 实际 = %v", *c.Rating)
	}
	if c.TotalEpisodes != nil {
		t.Errorf("⛔ totalEpisodes 为 0 时必须省略; 实际 = %v", *c.TotalEpisodes)
	}
	if c.Year != nil {
		t.Errorf("⛔ 无 release_date 时 year 必须省略; 实际 = %v", *c.Year)
	}
	// isCompleted 是三态里唯一【总是发】的: false 表示"连载中", 是有意义的值。
	if c.IsCompleted == nil {
		t.Error("⛔ isCompleted 必须总是有值 —— false 表示「连载中」, 省略会让客户端无法区分")
	}
}

func TestCard_有值时必须带出来(t *testing.T) {
	c := CardFromAnime(&animev1.Anime{
		Id: 570079, TitleCn: "Re：从零开始的异世界生活", CoverUrl: "https://x/c.jpg",
		Rating: 7.8, TotalEpisodes: 11, IsCompleted: false,
		ReleaseDate: timestamppb.New(time.Date(2026, 7, 5, 0, 0, 0, 0, SiteZone)),
	})
	if c.Rating == nil || *c.Rating != 7.8 {
		t.Errorf("rating: want 7.8, got %v", c.Rating)
	}
	if c.TotalEpisodes == nil || *c.TotalEpisodes != 11 {
		t.Errorf("totalEpisodes: want 11, got %v", c.TotalEpisodes)
	}
	if c.Year == nil || *c.Year != 2026 {
		t.Errorf("year: want 2026, got %v", c.Year)
	}
	if c.MediaType != api.MediaTypeAnime {
		t.Errorf("mediaType: want anime, got %v", c.MediaType)
	}
}

// ⭐ 这条钉的是"日期语义字段按 JST 取年"。
//
// 站内 release_date 存的是 JST 当天 00:00。若按 UTC 取年,
// 1 月 1 日的作品会变成【上一年】—— 而列表里只显示年份, 差一年没有任何症状。
// 本项目已经在别处踩过同一形状 (后端 DATE 带 JST 语义但按 UTC 序列化)。
//
// ⚠️⚠️ 输入【必须】钉成绝对时刻 (UTC), ⛔ 不能用被测的 SiteZone 变量构造 ——
// 第一版就是那么写的, 结果把 SiteZone 改成 UTC 后测试【照样通过】:
// 输入与输出同时变了, 差异被抵消, 等于拿被测对象当自己的预言机。
// 这条注释留着, 因为那个错误看起来完全合理。
func TestCard_年份按JST取_元旦不得跌回上一年(t *testing.T) {
	// 2025-12-31 15:00:00 UTC  ==  2026-01-01 00:00:00 JST
	// 按 JST 取年 → 2026 ✅ ; 按 UTC 取年 → 2025 ⛔
	utcInstant := time.Date(2025, 12, 31, 15, 0, 0, 0, time.UTC)
	c := CardFromAnime(&animev1.Anime{
		Id: 1, TitleCn: "元旦番",
		ReleaseDate: timestamppb.New(utcInstant),
	})
	if c.Year == nil {
		t.Fatal("year 不该为空")
	}
	if *c.Year != 2026 {
		t.Errorf("⛔ 元旦作品的年份跌回了上一年: want 2026, got %d —— 说明取年份时没按 JST", *c.Year)
	}
}

func TestCard_标题回落顺序_中文优先(t *testing.T) {
	cases := []struct {
		name             string
		cn, jp, en, want string
	}{
		{"有中文", "中文名", "日本語", "English", "中文名"},
		{"无中文回落日文", "", "日本語", "English", "日本語"},
		{"中日都无回落英文", "", "", "English", "English"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CardFromAnime(&animev1.Anime{Id: 1, TitleCn: tc.cn, TitleJp: tc.jp, TitleEn: tc.en}).Title
			if got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

// ⚠️ movie.runtime 与 av.duration 在 proto 里是【分钟】, 契约的 durationSeconds 是【秒】。
// 契约统一用秒是刻意的: 客户端不必按类型记单位。漏乘 60 不会报错, 只会让时长少 60 倍。
func TestCard_时长单位_分钟换算成秒(t *testing.T) {
	c := CardFromMovie(&moviev1.Movie{Id: 1, TitleCn: "教父", Runtime: 175})
	if c.DurationSeconds == nil || *c.DurationSeconds != 175*60 {
		t.Errorf("⛔ movie.runtime(分钟) 必须换算成秒: want %d, got %v", 175*60, c.DurationSeconds)
	}
	av := CardFromAV(&avv1.AV{Id: 1, Code: "ABC-123", Title: "标题", Duration: 120})
	if av.DurationSeconds == nil || *av.DurationSeconds != 120*60 {
		t.Errorf("⛔ av.duration(分钟) 必须换算成秒: want %d, got %v", 120*60, av.DurationSeconds)
	}
}

// av 的识别靠番号 —— 站内实际使用习惯, iOS 现有实现同此。
func TestCard_AV标题前缀番号(t *testing.T) {
	c := CardFromAV(&avv1.AV{Id: 1, Code: "EBWH-052", Title: "作品标题"})
	if c.Title != "EBWH-052 作品标题" {
		t.Errorf("want %q, got %q", "EBWH-052 作品标题", c.Title)
	}
	// 无标题时退化为纯番号, ⛔ 不留下尾随空格
	only := CardFromAV(&avv1.AV{Id: 1, Code: "EBWH-052"})
	if only.Title != "EBWH-052" {
		t.Errorf("want %q, got %q", "EBWH-052", only.Title)
	}
}

func TestCard_专辑带歌手(t *testing.T) {
	c := CardFromAlbum(&albumv1.Album{Id: 1, Title: "止伤雪", Artist: "许嵩"})
	if c.Artist == nil || *c.Artist != "许嵩" {
		t.Errorf("artist: want 许嵩, got %v", c.Artist)
	}
	if c.MediaType != api.MediaTypeAlbum {
		t.Errorf("mediaType: want album, got %v", c.MediaType)
	}
	// 无歌手时省略, ⛔ 不发空串
	no := CardFromAlbum(&albumv1.Album{Id: 2, Title: "无名"})
	if no.Artist != nil {
		t.Errorf("⛔ artist 为空串时必须省略; 实际 = %q", *no.Artist)
	}
}

// nil 输入不得 panic —— 下游返回的切片里可能有 nil 元素。
func TestCard_nil输入不panic(t *testing.T) {
	_ = CardFromAnime(nil)
	_ = CardFromDrama(nil)
	_ = CardFromMovie(nil)
	_ = CardFromAV(nil)
	_ = CardFromUraAnime(nil)
	_ = CardFromThreed(nil)
	_ = CardFromClip(nil)
	_ = CardFromAlbum(nil)
	if got := len(CardsFromAnime([]*animev1.Anime{nil, {Id: 1}, nil})); got != 1 {
		t.Errorf("批量映射应跳过 nil: want 1, got %d", got)
	}
}
