package shared

import (
	"testing"

	albumv1 "github.com/bukahou/geass/gen/media/album/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
)

// ⭐ 音声卡片: 封面恒为空串 (契约: 空串 = 这一类没有封面), 简介全文带上。
func Test音声卡片_空封面且带简介全文(t *testing.T) {
	desc := "丈夫常年在外……" + string(make([]rune, 0)) // 长度无关, 只看是否原样透传
	c := CardFromVoice(&voicev1.Voice{
		Id: 6, Title: "出轨公公的寂寞儿媳（上）", Series: "出轨公公的寂寞儿媳", EpisodeNo: 1,
		Author: "小烟、小琳", Description: desc, DurationSec: 2048,
	})
	if c.CoverUrl != "" {
		t.Fatalf("音声没有封面, coverUrl 必须是空串, 实际 %q", c.CoverUrl)
	}
	if c.Description == nil || *c.Description != desc {
		t.Fatalf("简介应原样全文透传, 实际 %v", c.Description)
	}
	if c.Author == nil || *c.Author != "小烟、小琳" {
		t.Fatalf("作者应原样给拼接串 (不切分), 实际 %v", c.Author)
	}
	if c.EpisodeNo == nil || *c.EpisodeNo != 1 || c.Series == nil {
		t.Fatalf("系列与集号应带上, 实际 series=%v episodeNo=%v", c.Series, c.EpisodeNo)
	}
	if c.DurationSeconds == nil || *c.DurationSeconds != 2048 {
		t.Fatalf("durationSeconds 应为 2048 (库里就是秒, 不乘 60), 实际 %v", c.DurationSeconds)
	}
}

// 单作: 系列与集号整个省略, ⛔ 不发 0 或空串。
func Test音声卡片_单作省略系列与集号(t *testing.T) {
	c := CardFromVoice(&voicev1.Voice{Id: 7, Title: "电话ntr"})
	if c.Series != nil || c.EpisodeNo != nil {
		t.Fatalf("单作不应带系列/集号, 实际 series=%v episodeNo=%v", c.Series, c.EpisodeNo)
	}
}

// ⛔ 简介只有 voice 的卡片带 —— 其余类型即使下游给了 description 也不得透出,
// 否则片库响应会被简介撑大几十 KB。阳性对照: 同样的输入 voice 是带的 (上一条测试)。
func Test卡片_非音声类型不带简介(t *testing.T) {
	if c := CardFromUraAnime(&uraanimev1.UraAnime{Id: 1, TitleJp: "x", Description: "简介"}); c.Description != nil {
		t.Fatal("里番卡片不应带 description")
	}
	if c := CardFromAlbum(&albumv1.Album{Id: 1, Title: "x", Description: "简介"}); c.Description != nil {
		t.Fatal("专辑卡片不应带 description")
	}
}
