package cardmeta

import (
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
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
		"voice":     Voice(nil),
	}
	for name, m := range cases {
		if !reflect.DeepEqual(m, Meta{}) {
			t.Errorf("%s: nil 输入应得零值, 实际 %+v", name, m)
		}
	}
}

// 七类视频的入库时刻都取自下游的 created_at (原样, 换算在 media); 音声不给。
func Test入库时刻_七类视频给音声不给(t *testing.T) {
	at := timestamppb.New(time.Date(2026, 12, 7, 5, 36, 23, 0, time.UTC))
	cases := map[string]Meta{
		"anime":     Anime(&animev1.Anime{CreatedAt: at}),
		"drama":     Drama(&dramav1.Drama{CreatedAt: at}),
		"movie":     Movie(&moviev1.Movie{CreatedAt: at}),
		"av":        AV(&avv1.AV{CreatedAt: at}),
		"ura_anime": UraAnime(&uraanimev1.UraAnime{CreatedAt: at}),
		"threed":    Threed(&threedv1.Threed{CreatedAt: at}),
		"clip":      Clip(&clipv1.Clip{CreatedAt: at}),
	}
	for name, m := range cases {
		if m.AddedAt == nil || !m.AddedAt.AsTime().Equal(at.AsTime()) {
			t.Errorf("%s: 入库时刻应为 %v, 实际 %v", name, at.AsTime(), m.AddedAt)
		}
	}
	if m := Voice(&voicev1.Voice{CreatedAt: at}); m.AddedAt != nil {
		t.Errorf("音声不给入库时刻, 实际 %v", m.AddedAt)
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

// 私密类型的卡片补充字段: 主演按库里的顺序拆开、最多 CastMax 个, castCount 是总人数; 番号与片名分开给。
func Test私密补充字段(t *testing.T) {
	m := AV(&avv1.AV{Code: "SSIS-936", Title: "片名", Actress: "A, B, A, C, D", Maker: "S1"})
	if m.Code != "SSIS-936" || m.WorkTitle != "片名" || m.Maker != "S1" {
		t.Fatalf("番号 / 片名 / 厂牌不符: %+v", m)
	}
	if !reflect.DeepEqual(m.Cast, []string{"A", "B", "C"}) || m.CastCount != 4 {
		t.Fatalf("主演不符 (去重、保序、最多 %d 个): %v / %d", CastMax, m.Cast, m.CastCount)
	}
	if m := AV(&avv1.AV{Code: "X-1"}); m.Cast != nil || m.CastCount != 0 {
		t.Fatalf("没有主演时不给: %+v", m)
	}
	if m := UraAnime(&uraanimev1.UraAnime{Maker: "M", Volume: 2, Series: "S"}); m.Maker != "M" || m.Volume != 2 || m.Series != "S" {
		t.Fatalf("里番制作 / 卷号 / 系列不符: %+v", m)
	}
	if m := Threed(&threedv1.Threed{Studio: "St", Volume: 1, Series: "T"}); m.Maker != "St" || m.Volume != 1 || m.Series != "T" {
		t.Fatalf("3D 工作室 / 卷号 / 系列不符: %+v", m)
	}
	// av 有系列列, 但卡片的 series 只给里番 / 3D (AV 的系列在资料行里, 卡片不写)
	if m := AV(&avv1.AV{Code: "X-1", Series: "AVS"}); m.Series != "" {
		t.Fatalf("AV 的卡片不给系列: %+v", m)
	}
	if m := Clip(&clipv1.Clip{Actors: "甲,乙"}); !reflect.DeepEqual(m.Cast, []string{"甲", "乙"}) || m.CastCount != 2 {
		t.Fatalf("短剧出演不符: %+v", m)
	}
}

// 音声的卡片字段: 作者原样 + 拆开的名字、集号、出品方 (maker) 与季、系列、作品类型、简介全文、时长 (秒)。
// 「我的」里的音声卡与浏览卡片都从这里取, 少一项「我的」里那一行就少一段字。
func Test音声补充字段(t *testing.T) {
	m := Voice(&voicev1.Voice{
		Title: "第一夜", Author: "小烟、小琳", DurationSec: 1834, Series: "夜话", EpisodeNo: 2,
		Studio: "步非烟", Season: 3, VoiceType: "audio_drama", Description: "简介全文",
	})
	want := Meta{
		DurationSeconds: 1834, Cast: []string{"小烟", "小琳"}, CastCount: 2, Maker: "步非烟", Series: "夜话",
		Author: "小烟、小琳", EpisodeNo: 2, SeasonNo: 3, VoiceType: "audio_drama", Description: "简介全文",
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("音声字段不符:\n 期望 %+v\n 实际 %+v", want, m)
	}
	// 单篇: 没有系列 / 集号 / 出品方 / 季 —— 全是零值, 不编
	if m := Voice(&voicev1.Voice{Title: "单篇", Author: "某人", DurationSec: 300, VoiceType: "hanmai"}); m.Series != "" || m.EpisodeNo != 0 || m.Maker != "" || m.SeasonNo != 0 {
		t.Fatalf("单篇不该带系列 / 集号 / 出品方 / 季: %+v", m)
	}
}
