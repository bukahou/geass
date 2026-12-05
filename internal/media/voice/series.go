package voice

import (
	"slices"
	"sort"

	"github.com/bukahou/geass/internal/namelist"
)

// seriesMinEpisodes 成系列的门槛: 两集以上。系列清单与「只要单篇」(singlesOnlyWhere) 共用, 两边互补。
const seriesMinEpisodes = 2

// SeriesSummary 系列清单的一项。
type SeriesSummary struct {
	Series           string
	Author           string // 第一集的作者串
	EpisodeCount     int
	TotalDurationSec int
	FirstEpisodeID   int64
}

// summarizeSeries 把按 (series, episode_no, id) 排好的各集归成系列 (纯函数)。
//
// 规则:
//   - 两集以上才算系列 (seriesMinEpisodes); 作者与类型都看第一集 (集号最小、同集号 id 最小)。
//   - voiceType 非空: 只留第一集是这个类型的系列。
//   - author 非空: 只留第一集的作者串 (按「、」拆开) 里有这个人的系列 —— 与 ListByAuthor 同一拆法。
//   - 顺序 (集数 DESC, 系列名 ASC)。
func summarizeSeries(eps []SeriesEpisode, voiceType, author string) []SeriesSummary {
	type group struct {
		sum   SeriesSummary
		first SeriesEpisode
	}
	var groups []*group
	index := map[string]*group{}
	for _, e := range eps {
		g, ok := index[e.Series]
		if !ok {
			g = &group{sum: SeriesSummary{Series: e.Series, Author: e.Author, FirstEpisodeID: e.ID}, first: e}
			index[e.Series] = g
			groups = append(groups, g)
		}
		g.sum.EpisodeCount++
		g.sum.TotalDurationSec += int(e.DurationSec)
	}
	out := make([]SeriesSummary, 0, len(groups))
	for _, g := range groups {
		if g.sum.EpisodeCount < seriesMinEpisodes {
			continue
		}
		if voiceType != "" && g.first.VoiceType != voiceType {
			continue
		}
		if author != "" && !slices.Contains(namelist.Split(g.first.Author, namelist.IdeographicComma), author) {
			continue
		}
		out = append(out, g.sum)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].EpisodeCount != out[j].EpisodeCount {
			return out[i].EpisodeCount > out[j].EpisodeCount
		}
		return out[i].Series < out[j].Series
	})
	return out
}
