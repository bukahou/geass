package uraanime

import (
	"sort"
	"time"

	"github.com/bukahou/geass/internal/media/shared"
)

// ===== 系列合并列表 (ListSeriesByFilter) =====
//
// 组合筛选的结果按系列合并: 条件按卷判断 (与 ListByFilter 同一组条件函数), 系列里任一卷命中就出现整个系列。
// 归组、门槛、位置、卡片上的每个数都在这里定 (纯函数), 仓储只给两份窄行。

// seriesMinVolumes 成系列的门槛: 全表两卷以上 (按全部卷算, ⛔ 不按命中的卷算)。不到的是单卷。
const seriesMinVolumes = 2

// seriesCoverMax 系列卡片带卷内顺序的前几卷封面 (与维度统计的系列项同一个数)。
const seriesCoverMax = 3

// FilterMatch 组合筛选命中的一卷 (窄行), 顺序同 ListByFilter。
type FilterMatch struct {
	ID  int64  `gorm:"column:id"`
	Raw string `gorm:"column:raw"`
}

// SeriesVolume 有系列名的一卷 (窄行), 顺序 = 卷内顺序 (seriesOrder)。Cover 是相对路径。
type SeriesVolume struct {
	ID          int64     `gorm:"column:id"`
	Raw         string    `gorm:"column:raw"`
	Cover       string    `gorm:"column:cover"`
	Maker       string    `gorm:"column:mk"`
	Year        int       `gorm:"column:y"`
	ReleaseDate time.Time `gorm:"column:release_date"`
	// Newest 「最新一卷」的名次 (1 = 最新; 与维度统计同一个排序), 只在同一系列里比较。
	Newest int `gorm:"column:newest"`
}

// SeriesCard 一个系列: 按全部卷算的信息 + 命中几卷。CoverURLs 出 service 时是完整 URL。
type SeriesCard struct {
	Series        string
	VolumeCount   int
	MatchedCount  int
	CoverURLs     []string
	Maker         string
	FirstYear     int
	LastYear      int
	LatestRelease time.Time // 零值 = 都不知道发行日
	FirstVolumeID int64
}

// SeriesListItem 合并列表的一项: Series 与 SingleID 恰好有一个 (SingleID 为 0 = 这一项是系列)。
type SeriesListItem struct {
	Series   *SeriesCard
	SingleID int64
}

// SeriesList 合并后的全部项 (已排好) 与系列数 / 单卷数。
type SeriesList struct {
	Items       []SeriesListItem
	SeriesTotal int
	SingleTotal int
}

// seriesKeyOf 一卷的系列名: 与维度统计、ListBySeries 同一个认法 (dimColumns 的系列列, 去两侧空白后整串)。
func seriesKeyOf(raw string) string {
	if vs := dimColumns[shared.DimSeries].Values(raw); len(vs) > 0 {
		return vs[0]
	}
	return ""
}

// buildSeriesList 把命中的卷合并成系列 / 单卷 (纯函数)。
//
//   - vols: 有系列名的全部卷, 卷内顺序 (ListSeriesVolumes)。matches: 命中的卷, ListByFilter 的顺序 (ListFilterMatches)。
//   - 系列 = 系列名在 vols 里有 seriesMinVolumes 卷以上; 其余命中的卷 (没有系列名、或系列只有一卷) 是单卷。
//   - 位置: 一项出现在它命中卷里排在最前的那一卷的位置 (matches 已按排序与 id 兜底排好, 首次出现即是)。
//   - 卡片: 卷数 = 这个系列名的全部卷 (与维度统计的 count 同一个认法); 年份跨度、最新一卷的制作与维度统计
//     (shared.AggregateFacetStats) 同一套规则; 前三卷封面、
//     第一卷按卷内顺序 (vols 的顺序); 最晚发行日取全部卷的最大值。
func buildSeriesList(vols []SeriesVolume, matches []FilterMatch) SeriesList {
	members := map[string][]SeriesVolume{}
	for _, v := range vols {
		if k := seriesKeyOf(v.Raw); k != "" {
			members[k] = append(members[k], v)
		}
	}
	stats := seriesStatsOf(vols)

	var out SeriesList
	cards := map[string]*SeriesCard{}
	for _, m := range matches {
		k := seriesKeyOf(m.Raw)
		vs := members[k]
		if k == "" || len(vs) < seriesMinVolumes {
			out.Items = append(out.Items, SeriesListItem{SingleID: m.ID})
			out.SingleTotal++
			continue
		}
		if c, ok := cards[k]; ok {
			c.MatchedCount++
			continue
		}
		c := seriesCardOf(k, vs, stats[k])
		c.MatchedCount = 1
		cards[k] = c
		out.Items = append(out.Items, SeriesListItem{Series: c})
		out.SeriesTotal++
	}
	return out
}

// seriesStatsOf 各系列的年份跨度 / 最新一卷的制作 —— 交给 shared.AggregateFacetStats (维度统计的同一套规则),
// 它要求新的在前, 所以先按 Newest 名次排 (名次由 SQL 的同一个排序给出, 这里不重新定义「新」)。
func seriesStatsOf(vols []SeriesVolume) map[string]shared.FacetStat {
	works := make([]shared.FacetWork, 0, len(vols))
	byNewest := append([]SeriesVolume(nil), vols...)
	sort.SliceStable(byNewest, func(i, j int) bool { return byNewest[i].Newest < byNewest[j].Newest })
	for _, v := range byNewest {
		works = append(works, shared.FacetWork{ID: v.ID, Raw: v.Raw, Cover: v.Cover, Year: v.Year, Maker: v.Maker})
	}
	out := map[string]shared.FacetStat{}
	for _, s := range shared.AggregateFacetStats(works, dimColumns[shared.DimSeries], true, "", 0, shared.FacetOrderCount) {
		out[s.Value] = s
	}
	return out
}

// seriesCardOf 系列卡片 (命中卷数由调用方累计)。vs 是这个系列的全部卷, 卷内顺序。
// ⚠️ stat.Images 不用: 那是维度统计按「卷号 → id」挑的前三卷, 这里按卷内顺序 (含发行日) 挑。
func seriesCardOf(series string, vs []SeriesVolume, stat shared.FacetStat) *SeriesCard {
	c := &SeriesCard{
		Series: series, VolumeCount: len(vs), Maker: stat.Maker,
		FirstYear: stat.FirstYear, LastYear: stat.LastYear, FirstVolumeID: vs[0].ID,
	}
	for _, v := range vs {
		if v.Cover != "" && len(c.CoverURLs) < seriesCoverMax {
			c.CoverURLs = append(c.CoverURLs, v.Cover)
		}
		if v.ReleaseDate.After(c.LatestRelease) {
			c.LatestRelease = v.ReleaseDate
		}
	}
	return c
}
