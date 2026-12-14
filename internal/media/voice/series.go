package voice

import (
	"slices"
	"sort"

	"github.com/bukahou/geass/internal/media/shared"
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
	VoiceType        string // 系列的类型, 看第一集 (与 SeriesFilter.VoiceType 同一口径)
	EpisodeCount     int
	TotalDurationSec int
	FirstEpisodeID   int64
}

// SeriesFilter 系列清单的可选过滤; 零值 = 不过滤。
type SeriesFilter struct {
	VoiceType string // 按第一集的类型
	Scope            // 出品方 / 季 (季按第一集)
	// Author 单个名字: 系列里任一集的作者串 (拆法同 ListByAuthor) 含这位就算。
	Author string
}

// seriesGroup 一个小系列 (出品方, 系列名) 的各集, 顺序同输入 (集号正序, 见 episodeOrder)。
type seriesGroup struct {
	key SeriesKey
	eps []SeriesEpisode
}

// isSeries 成系列 = 两集以上 (seriesMinEpisodes)。不到的是单篇。
func (g *seriesGroup) isSeries() bool { return len(g.eps) >= seriesMinEpisodes }

// first 第一集 (集号最小、同集号 id 最小): 系列的作者、类型、季都看它。
func (g *seriesGroup) first() SeriesEpisode { return g.eps[0] }

// hasAuthor 任一集的作者串里有这个名字 (按「、」拆开后整名, 与 dimColumns 的作者列同一拆法)。
func (g *seriesGroup) hasAuthor(name string) bool {
	col := dimColumns[shared.DimAuthor]
	for _, e := range g.eps {
		if slices.Contains(col.Values(e.Author), name) {
			return true
		}
	}
	return false
}

// groupBySeries 把按 (出品方, 系列名, 集号, id) 排好的各集按 SeriesKey 归组 (纯函数)。
// 组的先后是首次出现的顺序, 组内保持输入顺序; 没有系列名的不归组 (单篇)。
// ⭐ 系列清单与组合筛选素材都用这一份归组, 「几集算系列、第一集是哪集」只在这里与 isSeries / first 定。
func groupBySeries(eps []SeriesEpisode) []*seriesGroup {
	var groups []*seriesGroup
	index := map[SeriesKey]*seriesGroup{}
	for _, e := range eps {
		if e.Series == "" {
			continue
		}
		k := SeriesKey{Studio: e.Studio, Series: e.Series}
		g, ok := index[k]
		if !ok {
			g = &seriesGroup{key: k}
			index[k] = g
			groups = append(groups, g)
		}
		g.eps = append(g.eps, e)
	}
	return groups
}

// summarizeSeries 把按 (出品方, 系列名, 集号, id) 排好的各集归成系列 (纯函数)。
//
// 规则 (挑哪些系列、什么顺序) 见 selectSeries; 这里只把每个系列汇总成一项。
func summarizeSeries(eps []SeriesEpisode, f SeriesFilter) []SeriesSummary {
	groups := selectSeries(eps, f)
	out := make([]SeriesSummary, 0, len(groups))
	for _, g := range groups {
		first := g.first()
		sum := SeriesSummary{Series: first.Series, Studio: first.Studio, Season: first.Season, Author: first.Author,
			VoiceType: first.VoiceType, EpisodeCount: len(g.eps), FirstEpisodeID: first.ID}
		for _, e := range g.eps {
			sum.TotalDurationSec += int(e.DurationSec)
		}
		out = append(out, sum)
	}
	return out
}

// selectSeries 系列清单挑哪些、什么顺序 —— 系列清单 (ListSeries) 与组合筛选素材 (ListCatalog) 共用这一份 (纯函数)。
//
// 规则:
//   - 系列 = (出品方, 系列名) (SeriesKey); 两集以上才算系列 (seriesMinEpisodes)。
//   - 作者、类型、季都看第一集 (集号最小、同集号 id 最小) —— 跨季的系列整体算第一集那一季。
//   - 过滤: 类型 / 出品方 / 没有出品方 / 季 / 作者 (任一集含这位)。
//   - 顺序 (集数 DESC, 系列名 ASC, 出品方 ASC)。
func selectSeries(eps []SeriesEpisode, f SeriesFilter) []*seriesGroup {
	var out []*seriesGroup
	for _, g := range groupBySeries(eps) {
		if !g.isSeries() {
			continue
		}
		first := g.first()
		if f.VoiceType != "" && first.VoiceType != f.VoiceType {
			continue
		}
		if !f.Scope.matches(first.Studio, first.Season) {
			continue
		}
		if f.Author != "" && !g.hasAuthor(f.Author) {
			continue
		}
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.eps) != len(b.eps) {
			return len(a.eps) > len(b.eps)
		}
		if a.key.Series != b.key.Series {
			return a.key.Series < b.key.Series
		}
		return a.key.Studio < b.key.Studio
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
