package voice

import (
	"reflect"
	"testing"
)

// 系列清单: 两集以上才算; 作者与类型看第一集 (类型随清单给出, 网关按它取量词); 顺序 (集数 DESC, 名字 ASC)。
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
		{ID: 51, Series: "E", EpisodeNo: 1, Author: "柒柒", DurationSec: 10, VoiceType: "audio_drama"}, // 各集类型不一: 系列的类型看第一集
		{ID: 52, Series: "E", EpisodeNo: 2, Author: "柒柒", DurationSec: 10, VoiceType: "hanmai"},
	}
	got := summarizeSeries(eps, SeriesFilter{})
	want := []SeriesSummary{
		{Series: "B", Author: "点心", VoiceType: "audio_drama", EpisodeCount: 3, TotalDurationSec: 300, FirstEpisodeID: 21},
		{Series: "A", Author: "小烟、小琳", VoiceType: "audio_drama", EpisodeCount: 2, TotalDurationSec: 900, FirstEpisodeID: 11},
		{Series: "D", Author: "小烟儿", VoiceType: "hanmai", EpisodeCount: 2, TotalDurationSec: 20, FirstEpisodeID: 41},
		{Series: "E", Author: "柒柒", VoiceType: "audio_drama", EpisodeCount: 2, TotalDurationSec: 20, FirstEpisodeID: 51},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("系列清单不符\ngot  %+v\nwant %+v", got, want)
	}
	if got := summarizeSeries(eps, SeriesFilter{VoiceType: "hanmai"}); len(got) != 1 || got[0].Series != "D" {
		t.Fatalf("类型过滤不符: %+v", got)
	}
}
