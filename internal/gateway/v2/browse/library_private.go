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

// privateExtras 片库目录里只给有 content:adult 的人的那部分: 每类的维度计数与年份跨度、私密年份柱图的原始数。
type privateExtras struct {
	facetTotals map[api.MediaType][]api.FacetTotal
	years       map[api.MediaType][]releaseYearCount // privateYearChart.types 各类; 取不到的那类不在里面
}

// fetchPrivateExtras 并发取: 每类每个维度一次 ListFacetStats (全量, 只用条数)、私密柱图的几类各一次 ListReleaseYearCounts。
// ⚠️ 单项失败 = 那一项省略 (记降级日志), ⛔ 不拖累目录 —— 与 section 的降级同一条规矩。
func (h *Handler) fetchPrivateExtras(ctx context.Context) privateExtras {
	out := privateExtras{facetTotals: map[api.MediaType][]api.FacetTotal{}}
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
				stats, err := h.listFacetStats(ctx, mt, dim, "", 0, "")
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
	wg.Add(1)
	go func() {
		defer wg.Done()
		out.years = h.fetchYearCountsOf(ctx, privateYearChart.types)
	}()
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
