package browse

import (
	"context"
	"slices"
	"sync"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// yearChartSpec 一张「各年份作品数」叠柱图的参数 —— 公开 / 私密两张同一个结构、同一个构造函数 (build)。
type yearChartSpec struct {
	// types 进这张图的类型, 也是每柱 counts 的固定顺序 (客户端按位置自下而上叠、配色)。
	// 只放发布日靠得住、且 fetchYearCounts 支持的类型。
	types []api.MediaType
	// since > 0: 逐年的柱从这一年画起, 更早的作品并成第一柱; 0 = 从最早有作品的那年逐年画, 没有合并柱。
	since int
}

var (
	// publicYearChart 公开首页: 动画与电影 (剧集不进这张图)。
	// ⭐ since 2000: 早年作品零星, 逐年排会把图拉成一长条空白 —— 这是分柱的取舍, 不改变任何一个数。
	//mediatype:except drama album song av ura_anime threed clip voice -- 公开首页只画动画与电影
	publicYearChart = yearChartSpec{types: []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie}, since: 2000}
	// privateYearChart 私密首页: clip 的发布日不可靠 (shared.ReleaseDateReliable, 测试核对)、voice 没有发布日。
	//mediatype:except anime drama movie album song clip voice -- 只有私密类型; clip 与 voice 的原因见上
	privateYearChart = yearChartSpec{types: []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed}}
)

// libraryYearCharts 片库目录的两张年份柱图。⭐ 私密那张只给有 content:adult 的调用者 (与私密 section 同一规矩),
// ⛔ 不靠"没取数所以是空的"来保证 —— 在这里显式判。
func libraryYearCharts(canAdult bool, public, private map[api.MediaType][]releaseYearCount) (pub, priv *api.YearChart) {
	pub = publicYearChart.build(public)
	if canAdult {
		priv = privateYearChart.build(private)
	}
	return pub, priv
}

// build 把各类「年份 → 作品数」叠成一年一柱: 年份升序且连续 (中间没有作品的年份各项为 0), 每柱 counts 按 types 的顺序。
//
//   - 某一类没取到 (不在 years 里) → nil (整张省略): ⛔ 不把取不到的那类画成 0, 那是编出来的数
//   - 所有类都没有作品 → nil
//   - since > 0: 早于 since 的作品并成第一柱 (earlier, year = since-1); 一部都没有就没有这一柱
func (sp yearChartSpec) build(years map[api.MediaType][]releaseYearCount) *api.YearChart {
	at := make([]map[int]int, len(sp.types))
	first, last := 0, 0
	for k, mt := range sp.types {
		ys, ok := years[mt]
		if !ok {
			return nil
		}
		at[k] = make(map[int]int, len(ys))
		for _, y := range ys {
			at[k][y.Year] += y.Count
			if first == 0 || y.Year < first {
				first = y.Year
			}
			if y.Year > last {
				last = y.Year
			}
		}
	}
	if first == 0 {
		return nil
	}
	stack := func(year int, countOf func(k int) int) api.YearStack {
		st := api.YearStack{Year: year, Counts: make([]api.TypeCount, 0, len(sp.types))}
		for k, mt := range sp.types {
			n := countOf(k)
			st.Counts = append(st.Counts, api.TypeCount{MediaType: mt, Count: n})
			st.Total += n
		}
		return st
	}
	cols := make([]api.YearStack, 0, last-first+2)
	start := first
	if sp.since > 0 {
		start = sp.since
		early := stack(sp.since-1, func(k int) int {
			n := 0
			for y, c := range at[k] {
				if y < sp.since {
					n += c
				}
			}
			return n
		})
		if early.Total > 0 {
			earlier := true
			early.Earlier = &earlier
			cols = append(cols, early)
		}
	}
	for y := start; y <= last; y++ {
		cols = append(cols, stack(y, func(k int) int { return at[k][y] }))
	}
	chart := &api.YearChart{MediaTypes: slices.Clone(sp.types), Columns: cols}
	if sp.since > 0 {
		since := sp.since
		chart.Since = &since
	}
	return chart
}

// fetchYearCountsOf 并发取这几类各年份的作品数 (每类一次 ListReleaseYearCounts)。
// ⚠️ 取不到的那类【不在】结果里 (记降级日志) —— build 据此整张省略; 取到了但没有作品的是空切片, 不是缺失。
func (h *Handler) fetchYearCountsOf(ctx context.Context, types []api.MediaType) map[api.MediaType][]releaseYearCount {
	out := make(map[api.MediaType][]releaseYearCount, len(types))
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for _, mt := range types {
		wg.Add(1)
		go func(mt api.MediaType) {
			defer wg.Done()
			items, err := h.fetchYearCounts(ctx, mt)
			if err != nil {
				shared.LogDegraded(ctx, "browse.library.years", err, "media_type", string(mt))
				return
			}
			if items == nil {
				items = []releaseYearCount{}
			}
			mu.Lock()
			out[mt] = items
			mu.Unlock()
		}(mt)
	}
	wg.Wait()
	return out
}
