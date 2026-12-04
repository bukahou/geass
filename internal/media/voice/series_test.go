package voice

import (
	"reflect"
	"testing"
)

// 系列清单: 两集以上才算; 作者与类型看第一集; 作者按「、」拆开精确匹配; 顺序 (集数 DESC, 名字 ASC)。
func TestSummarizeSeries(t *testing.T) {
	eps := []SeriesEpisode{ // 已按 (series, episode_no, id) 排好
		{ID: 11, Series: "A", EpisodeNo: 1, Author: "小烟、小琳", DurationSec: 600, VoiceType: "audio_drama"},
		{ID: 12, Series: "A", EpisodeNo: 2, Author: "小烟", DurationSec: 300, VoiceType: "audio_drama"},
		{ID: 21, Series: "B", EpisodeNo: 1, Author: "点心", DurationSec: 100, VoiceType: "audio_drama"},
		{ID: 22, Series: "B", EpisodeNo: 2, Author: "点心", DurationSec: 100, VoiceType: "audio_drama"},
		{ID: 23, Series: "B", EpisodeNo: 3, Author: "点心", DurationSec: 100, VoiceType: "audio_drama"},
		{ID: 31, Series: "C", EpisodeNo: 1, Author: "小烟", DurationSec: 50, VoiceType: "hanmai"}, // 只有一集: 不算系列
		{ID: 41, Series: "D", EpisodeNo: 1, Author: "小烟儿", DurationSec: 10, VoiceType: "hanmai"},
		{ID: 42, Series: "D", EpisodeNo: 2, Author: "小烟儿", DurationSec: 10, VoiceType: "hanmai"},
	}
	got := summarizeSeries(eps, "", "")
	want := []SeriesSummary{
		{Series: "B", Author: "点心", EpisodeCount: 3, TotalDurationSec: 300, FirstEpisodeID: 21},
		{Series: "A", Author: "小烟、小琳", EpisodeCount: 2, TotalDurationSec: 900, FirstEpisodeID: 11},
		{Series: "D", Author: "小烟儿", EpisodeCount: 2, TotalDurationSec: 20, FirstEpisodeID: 41},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("系列清单不符\ngot  %+v\nwant %+v", got, want)
	}
	// 作者精确匹配: 「小烟」只命中 A (不命中名字相近的「小烟儿」)
	if got := summarizeSeries(eps, "", "小烟"); len(got) != 1 || got[0].Series != "A" {
		t.Fatalf("作者过滤不符: %+v", got)
	}
	if got := summarizeSeries(eps, "hanmai", ""); len(got) != 1 || got[0].Series != "D" {
		t.Fatalf("类型过滤不符: %+v", got)
	}
}
