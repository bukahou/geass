package shared

import (
	"testing"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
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

// 出品方放进 maker (与 threed 的工作室同一个字段), 季号放进 seasonNo; 没有就省略。
func Test音声卡片_出品方与季号(t *testing.T) {
	c := CardFromVoice(&voicev1.Voice{Id: 15, Title: "舅妈的诱惑2", Studio: "步非烟", Season: 2})
	if c.Maker == nil || *c.Maker != "步非烟" || c.SeasonNo == nil || *c.SeasonNo != 2 {
		t.Fatalf("应带 maker=步非烟 seasonNo=2, 实际 maker=%v seasonNo=%v", c.Maker, c.SeasonNo)
	}
	if c := CardFromVoice(&voicev1.Voice{Id: 60, Title: "x"}); c.Maker != nil || c.SeasonNo != nil {
		t.Fatalf("没有出品方 / 季时应省略, 实际 maker=%v seasonNo=%v", c.Maker, c.SeasonNo)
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
	if c := CardFromMusicAlbum(&musicv1.Album{Id: 1, Title: "x", Description: "简介"}); c.Description != nil {
		t.Fatal("专辑卡片不应带 description")
	}
}

// 音声卡片的类型与逐个名字: voiceType 原样给下游字面量; cast 是作者按「、」拆开的名字 (author 仍是拼接串); 没有就省略。
func Test音声卡片_类型与拆开的作者(t *testing.T) {
	c := CardFromVoice(&voicev1.Voice{Id: 51, Title: "放浪的岳母4", Author: "点心、沙拉、小瑶", VoiceType: "audio_drama"})
	if c.VoiceType == nil || string(*c.VoiceType) != "audio_drama" {
		t.Fatalf("voiceType 应为 audio_drama, 实际 %v", c.VoiceType)
	}
	if c.Cast == nil || len(*c.Cast) != 3 || (*c.Cast)[2] != "小瑶" || c.CastCount == nil || *c.CastCount != 3 {
		t.Fatalf("cast 应是拆开的三个名字, 实际 %v / %v", c.Cast, c.CastCount)
	}
	if c.Author == nil || *c.Author != "点心、沙拉、小瑶" {
		t.Fatalf("author 仍是原样的拼接串, 实际 %v", c.Author)
	}
	bare := CardFromVoice(&voicev1.Voice{Id: 8, Title: "无名"})
	if bare.VoiceType != nil || bare.Cast != nil || bare.CastCount != nil {
		t.Fatalf("没有类型 / 作者时省略, 实际 %+v", bare)
	}
}

// 音声卡片的集号量词按这一集的库, 与 episodeNo 同给同省略。
func Test音声卡片_集号量词按库(t *testing.T) {
	for _, c := range []struct {
		v    *voicev1.Voice
		want *string
	}{
		{&voicev1.Voice{Id: 1, EpisodeNo: 3, VoiceType: "hanmai"}, strPtr("首")},
		{&voicev1.Voice{Id: 2, EpisodeNo: 2, VoiceType: "audio_drama"}, strPtr("集")},
		{&voicev1.Voice{Id: 3, VoiceType: "hanmai"}, nil}, // 单篇没有集号
	} {
		got := CardFromVoice(c.v).EpisodeMeasureWord
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("id=%d: episodeMeasureWord 应 %v, 实际 %v", c.v.GetId(), omitted(c.want), omitted(got))
		}
	}
}

func omitted(p *string) string {
	if p == nil {
		return "<省略>"
	}
	return *p
}
