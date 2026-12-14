package voice

import (
	"errors"
	"fmt"
	"sort"
)

// ErrInvalidScope 出品方 / 季的筛选自相矛盾或越界 (api 层映射成 InvalidArgument)。
var ErrInvalidScope = errors.New("出品方 / 季筛选不合法")

// Scope 出品方 / 季的筛选 (全部音声与系列清单共用); 零值 = 不过滤。
type Scope struct {
	Studio   string // 只要这个出品方的 (精确匹配)
	NoStudio bool   // 只要没有出品方的 (分类页的「其他」)
	Season   int32  // 只要这一季的; 0 = 不过滤
}

// Validate 出品方与「没有出品方」同时给、季为负 → ErrInvalidScope (包一层说明, 文案一行: 它原样进 400 响应)。
// ⭐ 执行方自己守门: 矛盾的条件查出空集看起来像「这一类是空的」, 比报错更难查。
func (sc Scope) Validate() error {
	if sc.Studio != "" && sc.NoStudio {
		return fmt.Errorf("%w: studio 与 no_studio 不能同时给", ErrInvalidScope)
	}
	if sc.Season < 0 {
		return fmt.Errorf("%w: season 不能为负", ErrInvalidScope)
	}
	return nil
}

// matches 一个 (出品方, 季) 是否在筛选内 —— 与 repository 的 applyScope 同一组条件 (那边落在 SQL)。
func (sc Scope) matches(studio string, season int32) bool {
	if sc.Studio != "" && studio != sc.Studio {
		return false
	}
	if sc.NoStudio && studio != "" {
		return false
	}
	return sc.Season == 0 || season == sc.Season
}

// TypeCounts 件数按类型 (voice_type) 拆开: 类型 → 件数, 各项之和 = 对应的总件数。
// 一个出品方 / 季 / 作者的作品可能跨两个类型, 客户端按类型配量词 (音声「集」、喊麦「首」) 拆开显示。
type TypeCounts map[string]int

func (c TypeCounts) add(voiceType string, n int) {
	if n > 0 {
		c[voiceType] += n
	}
}

func (c TypeCounts) total() int {
	n := 0
	for _, x := range c {
		n += x
	}
	return n
}

// SeasonStat 出品方内一季的计数。
type SeasonStat struct {
	Season      int32
	WorkCount   int
	WorkCounts  TypeCounts // WorkCount 按类型拆开
	SeriesCount int
}

// StudioStat 一个出品方的计数与它的各季。
type StudioStat struct {
	Studio      string
	WorkCount   int
	WorkCounts  TypeCounts // WorkCount 按类型拆开
	SeriesCount int
	Seasons     []SeasonStat // 季从小到大, 只列有季号的
}

// StudioList 分类页的出品方 / 季清单。
type StudioList struct {
	Items              []StudioStat // 有出品方的, 作品数从多到少 (同数按名字)
	NoStudioWorks      int          // 没有出品方的作品数
	NoStudioWorkCounts TypeCounts   // NoStudioWorks 按类型拆开
	NoStudioSeries     int          // 没有出品方的系列数
}

// buildStudioList 由每个 (出品方, 季) 的作品数与系列清单拼出出品方清单 (纯函数)。
// series 是不带过滤的系列清单 (summarizeSeries), 系列数因此与系列网格用同一条门槛、季按第一集。
func buildStudioList(works []StudioSeasonCount, series []SeriesSummary) StudioList {
	type key struct {
		studio string
		season int32
	}
	seriesN := map[key]int{}
	studioSeriesN := map[string]int{}
	for _, x := range series {
		seriesN[key{x.Studio, x.Season}]++
		studioSeriesN[x.Studio]++
	}
	out := StudioList{NoStudioWorkCounts: TypeCounts{}}
	index := map[string]int{}
	seasonIndex := map[key]int{} // (出品方, 季) → 在该出品方 Seasons 里的位置: 同一季按类型分成多行, 合成一项
	for _, w := range works {
		if w.Studio == "" {
			out.NoStudioWorks += w.Works
			out.NoStudioWorkCounts.add(w.VoiceType, w.Works)
			continue
		}
		i, ok := index[w.Studio]
		if !ok {
			i = len(out.Items)
			index[w.Studio] = i
			out.Items = append(out.Items, StudioStat{Studio: w.Studio, WorkCounts: TypeCounts{}, SeriesCount: studioSeriesN[w.Studio]})
		}
		st := &out.Items[i]
		st.WorkCount += w.Works
		st.WorkCounts.add(w.VoiceType, w.Works)
		if w.Season != 0 {
			k := key{w.Studio, w.Season}
			j, ok := seasonIndex[k]
			if !ok {
				j = len(st.Seasons)
				seasonIndex[k] = j
				st.Seasons = append(st.Seasons, SeasonStat{Season: w.Season, WorkCounts: TypeCounts{}, SeriesCount: seriesN[k]})
			}
			st.Seasons[j].WorkCount += w.Works
			st.Seasons[j].WorkCounts.add(w.VoiceType, w.Works)
		}
	}
	out.NoStudioSeries = studioSeriesN[""]
	for i := range out.Items {
		sort.Slice(out.Items[i].Seasons, func(a, b int) bool { return out.Items[i].Seasons[a].Season < out.Items[i].Seasons[b].Season })
	}
	rank := studioRank(works)
	sort.SliceStable(out.Items, func(a, b int) bool { return rank(out.Items[a].Studio, out.Items[b].Studio) })
	return out
}

// studioRank 出品方的先后: 作品数从多到少 (同数按名字), 没有出品方 (空串) 最后。分组与出品方清单同一个顺序。
func studioRank(works []StudioSeasonCount) func(a, b string) bool {
	total := map[string]int{}
	for _, w := range works {
		total[w.Studio] += w.Works
	}
	return func(a, b string) bool {
		if (a == "") != (b == "") {
			return b == ""
		}
		if total[a] != total[b] {
			return total[a] > total[b]
		}
		return a < b
	}
}
