package browse

import (
	"context"
	"sync"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// privateFacetTotals 私密分类页头部那一句数的维度, 按显示顺序 (「111 位主演 · 72 家厂牌」)。
//
// ⭐ 每个组合都必须在 privateFacetDims 里 (计数口径与 top-facets 同一份 ListFacetStats) —— 测试逐个核对。
var privateFacetTotals = map[api.MediaType][]api.FacetField{
	api.MediaTypeAv:       {api.FacetFieldActress, api.FacetFieldMaker},
	api.MediaTypeUraanime: {api.FacetFieldSeries, api.FacetFieldMaker},
	api.MediaTypeThreed:   {api.FacetFieldStudio, api.FacetFieldSeries},
	api.MediaTypeClip:     {api.FacetFieldActor},
}

// privateYearTypes 进私密年份柱图的类型 (发布日靠得住的), 也是每年 counts 的固定顺序。
// clip 的发布日不可靠、voice 没有发布日 (与 /years 的支持范围同一条理由)。
var privateYearTypes = []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed}

// privateExtras 片库目录里只给有 content:adult 的人的那部分: 每类的维度计数与年份跨度、私密年份柱图。
type privateExtras struct {
	facetTotals map[api.MediaType][]api.FacetTotal
	years       map[api.MediaType][]api.YearCount
}

// fetchPrivateExtras 并发取: 每类每个维度一次 ListFacetStats (全量, 只用条数)、三类各一次 ListReleaseYearCounts。
// ⚠️ 单项失败 = 那一项省略 (记降级日志), ⛔ 不拖累目录 —— 与 section 的降级同一条规矩。
func (h *Handler) fetchPrivateExtras(ctx context.Context) privateExtras {
	out := privateExtras{facetTotals: map[api.MediaType][]api.FacetTotal{}, years: map[api.MediaType][]api.YearCount{}}
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	totals := map[api.MediaType][]*api.FacetTotal{}
	for mt, fields := range privateFacetTotals {
		totals[mt] = make([]*api.FacetTotal, len(fields))
		for i, f := range fields {
			dim, ok := privateFacetDim(mt, f)
			if !ok {
				continue
			}
			wg.Add(1)
			go func(mt api.MediaType, i int, f api.FacetField) {
				defer wg.Done()
				stats, err := h.listFacetStats(ctx, mt, dim, "", 0)
				if err != nil {
					shared.LogDegraded(ctx, "browse.library.facetTotal", err, "media_type", string(mt), "field", string(f))
					return
				}
				mu.Lock()
				totals[mt][i] = &api.FacetTotal{Field: f, Count: len(stats)}
				mu.Unlock()
			}(mt, i, f)
		}
	}
	for _, mt := range privateYearTypes {
		wg.Add(1)
		go func(mt api.MediaType) {
			defer wg.Done()
			items, err := h.fetchYearCounts(ctx, mt)
			if err != nil {
				shared.LogDegraded(ctx, "browse.library.years", err, "media_type", string(mt))
				return
			}
			mu.Lock()
			out.years[mt] = items
			mu.Unlock()
		}(mt)
	}
	wg.Wait()
	for mt, ts := range totals {
		for _, t := range ts {
			if t != nil {
				out.facetTotals[mt] = append(out.facetTotals[mt], *t)
			}
		}
	}
	return out
}

// applyTo 把某一类的维度计数与年份跨度填进它的 section (没有就省略)。
func (x privateExtras) applyTo(sec *api.LibrarySection) {
	if ts := x.facetTotals[sec.MediaType]; len(ts) > 0 {
		sec.FacetTotals = &ts
	}
	if ys := x.years[sec.MediaType]; len(ys) > 0 {
		first, last := ys[0].Year, ys[len(ys)-1].Year // 下游给的是年份升序
		sec.FirstYear, sec.LastYear = &first, &last
	}
}

// yearStacks 私密年份柱图: privateYearTypes 各年份的作品数叠成一年一项, 年份升序且连续 (中间没有作品的年份各项为 0)。
// 某一类取不到时它那一格记 0 (仍按固定顺序给出, 客户端按位置配色); 三类都没有数据时 nil (省略)。
func yearStacks(years map[api.MediaType][]api.YearCount) []api.YearStack {
	first, last := 0, 0
	for _, mt := range privateYearTypes {
		for _, y := range years[mt] {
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
	at := make([]map[int]int, len(privateYearTypes))
	for k, mt := range privateYearTypes {
		at[k] = map[int]int{}
		for _, y := range years[mt] {
			at[k][y.Year] = y.Count
		}
	}
	out := make([]api.YearStack, 0, last-first+1)
	for y := first; y <= last; y++ {
		st := api.YearStack{Year: y, Counts: make([]api.TypeCount, 0, len(privateYearTypes))}
		for k, mt := range privateYearTypes {
			n := at[k][y]
			st.Counts = append(st.Counts, api.TypeCount{MediaType: mt, Count: n})
			st.Total += n
		}
		out = append(out, st)
	}
	return out
}
