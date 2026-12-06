package voice

import (
	"sort"
)

// seriesMinEpisodes 成系列的门槛: 两集以上。系列清单与「只要单篇」(singlesOnlyWhere) 共用, 两边互补。
const seriesMinEpisodes = 2

// SeriesKey 一个小系列的身份: (出品方, 系列名)。
//
// ⭐ 不同出品方可以有同名系列 (千媚的喊麦「教师妈妈」与步非烟的「教师妈妈」), 只按名字会把两家排成一个系列、连着播。
// 出品方空串 = 没有出品方 (库里 NULL 与 ” 都是), 也是身份的一部分: 空只和空归一组。
// SQL 侧的同一规则见 repository 的 studioKey / seriesKeyInner。
type SeriesKey struct {
	Studio string
	Series string
}

// SeriesSummary 系列清单的一项。
type SeriesSummary struct {
	Series           string
	Studio           string // 出品方; 没有为空串
	Season           int32  // 第一集的季号; 没有为 0
	Author           string // 第一集的作者串
	EpisodeCount     int
	TotalDurationSec int
	FirstEpisodeID   int64
}

// SeriesFilter 系列清单的可选过滤; 零值 = 不过滤。
type SeriesFilter struct {
	VoiceType string // 按第一集的类型
	Scope            // 出品方 / 季 (季按第一集)
}

// summarizeSeries 把按 (出品方, 系列名, 集号, id) 排好的各集归成系列 (纯函数)。
//
// 规则:
//   - 系列 = (出品方, 系列名) (SeriesKey); 两集以上才算系列 (seriesMinEpisodes)。
//   - 作者、类型、季都看第一集 (集号最小、同集号 id 最小) —— 跨季的系列整体算第一集那一季。
//   - 过滤: 类型 / 出品方 / 没有出品方 / 季。
//   - 顺序 (集数 DESC, 系列名 ASC, 出品方 ASC)。
func summarizeSeries(eps []SeriesEpisode, f SeriesFilter) []SeriesSummary {
	type group struct {
		sum   SeriesSummary
		first SeriesEpisode
	}
	var groups []*group
	index := map[SeriesKey]*group{}
	for _, e := range eps {
		k := SeriesKey{Studio: e.Studio, Series: e.Series}
		g, ok := index[k]
		if !ok {
			g = &group{sum: SeriesSummary{Series: e.Series, Studio: e.Studio, Season: e.Season, Author: e.Author, FirstEpisodeID: e.ID}, first: e}
			index[k] = g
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
		if f.VoiceType != "" && g.first.VoiceType != f.VoiceType {
			continue
		}
		if !f.Scope.matches(g.sum.Studio, g.sum.Season) {
			continue
		}
		out = append(out, g.sum)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.EpisodeCount != b.EpisodeCount {
			return a.EpisodeCount > b.EpisodeCount
		}
		if a.Series != b.Series {
			return a.Series < b.Series
		}
		return a.Studio < b.Studio
	})
	return out
}

// SeriesGroup 系列清单按「出品方 · 季」分的一组。
type SeriesGroup struct {
	Studio string // 没有出品方为空串
	Season int32  // 没有季为 0
	Items  []SeriesSummary
}

// groupSeries 把系列清单按 (出品方, 季) 分组 (纯函数)。
//
// 顺序: 出品方按作品数从多到少 (同数按名字), 没有出品方的组最后; 同一出品方内季从小到大, 没有季的组最后;
// 组内保持 items 的顺序 (集数从多到少)。works 是每个 (出品方, 季) 的作品数, 出品方的作品数是各季之和。
func groupSeries(items []SeriesSummary, works []StudioSeasonCount) []SeriesGroup {
	type key struct {
		studio string
		season int32
	}
	var keys []key
	index := map[key]int{}
	var out []SeriesGroup
	for _, x := range items {
		k := key{x.Studio, x.Season}
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			keys = append(keys, k)
			out = append(out, SeriesGroup{Studio: x.Studio, Season: x.Season})
		}
		out[i].Items = append(out[i].Items, x)
	}
	rank := studioRank(works)
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		ka, kb := keys[order[a]], keys[order[b]]
		if ka.studio != kb.studio {
			return rank(ka.studio, kb.studio)
		}
		return seasonLess(ka.season, kb.season)
	})
	sorted := make([]SeriesGroup, len(out))
	for i, j := range order {
		sorted[i] = out[j]
	}
	return sorted
}

// seasonLess 季从小到大, 没有季 (0) 的排最后。
func seasonLess(a, b int32) bool {
	if (a == 0) != (b == 0) {
		return b == 0
	}
	return a < b
}
