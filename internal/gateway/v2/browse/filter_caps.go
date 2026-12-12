package browse

import (
	"fmt"
	"slices"
	"strings"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// yearUnit 组合筛选按年份筛的单位。
type yearUnit int

const (
	// yearsNone 不能按年份筛 (years / decades / yearUnknown 都 400)。
	yearsNone yearUnit = iota
	// yearsByYear 按单年 (请求用 years)。
	yearsByYear
	// yearsByDecade 按年代 (请求用 decades, 1990 = 1990–1999)。
	yearsByDecade
)

// filterCaps 一类在组合筛选里开放什么。
type filterCaps struct {
	// orders 可选排序 (显示顺序), 第一个是默认。
	orders []api.BrowseOrder
	years  yearUnit
	// facets 可选维度 (显示顺序); 每个都必须在 topFacetDim 的表里 (取值清单走 top-facets, 匹配走同一个下游维度)。
	facets []api.FacetField
}

// browseFilterCaps 组合筛选每类开放什么 —— 唯一一份: /query 的校验与 /filter-options 的输出都读它 (测试逐个核对)。
//
// ⭐ 不在表里的类型 /query 与 /filter-options 都 400 (anime 有自己的 /browse/anime/query)。
// ⭐ 发行日靠不住的类型 (shared.ReleaseDateReliable) 不给年份筛选、不给发布排序。
var browseFilterCaps = map[api.MediaType]filterCaps{
	api.MediaTypeMovie: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc, api.BrowseOrderRatingDesc},
		years:  yearsByDecade,
		facets: []api.FacetField{api.FacetFieldDirector, api.FacetFieldActor, api.FacetFieldCountry},
	},
	api.MediaTypeDrama: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc, api.BrowseOrderRatingDesc},
		years:  yearsByYear,
		facets: []api.FacetField{api.FacetFieldCountry},
	},
	api.MediaTypeAv: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc},
		years:  yearsByYear,
		facets: []api.FacetField{api.FacetFieldActress, api.FacetFieldMaker, api.FacetFieldLabel, api.FacetFieldSeries},
	},
	api.MediaTypeUraanime: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc},
		years:  yearsByYear,
		facets: []api.FacetField{api.FacetFieldSeries, api.FacetFieldMaker, api.FacetFieldLabel},
	},
	api.MediaTypeThreed: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc},
		years:  yearsByYear,
		facets: []api.FacetField{api.FacetFieldStudio, api.FacetFieldSeries},
	},
	api.MediaTypeClip: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc},
		years:  yearsNone,
		facets: []api.FacetField{api.FacetFieldActor},
	},
}

// browseOrderLabels 排序的中文名。
var browseOrderLabels = map[api.BrowseOrder]string{
	api.BrowseOrderAddedDesc:   "最新入库",
	api.BrowseOrderReleaseDesc: "最新发布",
	api.BrowseOrderRatingDesc:  "评分最高",
}

// filterFacetLabels 维度的中文名 (与资料行 DetailInfoKey 的叫法相同); 个别类型的叫法不同, 见 filterFacetLabelOf。
var filterFacetLabels = map[api.FacetField]string{
	api.FacetFieldStudio:   "工作室",
	api.FacetFieldDirector: "导演",
	api.FacetFieldActor:    "主演",
	api.FacetFieldActress:  "主演",
	api.FacetFieldSeries:   "系列",
	api.FacetFieldMaker:    "厂牌",
	api.FacetFieldLabel:    "品牌",
	api.FacetFieldCountry:  "国家 / 地区",
}

// filterFacetLabelOf 维度在这一类下的中文名: uraanime 的 maker 是「制作」(av 是「厂牌」, 两者不同名), clip 的 actor 是「出演」。
func filterFacetLabelOf(mt api.MediaType, f api.FacetField) string {
	switch {
	case mt == api.MediaTypeUraanime && f == api.FacetFieldMaker:
		return "制作"
	case mt == api.MediaTypeClip && f == api.FacetFieldActor:
		return "出演"
	}
	return filterFacetLabels[f]
}

// 组合筛选请求的数量上限 (与契约的 maxItems 相同)。
const (
	maxFilterYears   = 50
	maxFilterDecades = 20
	maxFilterValue   = 255
)

// filterCapsOf 这一类的组合筛选能力; 表外的类型 400。
func filterCapsOf(mt api.MediaType) (filterCaps, error) {
	c, ok := browseFilterCaps[mt]
	if !ok {
		return filterCaps{}, shared.BadRequest(fmt.Sprintf("%s 没有组合筛选 (支持 movie / drama / av / uraanime / threed / clip; anime 用 /browse/anime/query)", mt))
	}
	return c, nil
}

// filterOf 校验请求并翻成下游的条件。不合法一律 400, ⛔ 不静默取一边、不回落默认值。
//
// 年代在这里展开成年份 (1990 → 1990…1999) 交给下游; 计数侧按 decadeOf 把年份并成年代 —— 分组规则只在这一个文件。
func (c filterCaps) filterOf(mt api.MediaType, in *api.BrowseQueryInput) (*facetv1.Filter, error) {
	out := &facetv1.Filter{}

	order := api.BrowseOrderAddedDesc
	if in.Order != nil {
		order = *in.Order
		if !order.Valid() {
			return nil, shared.BadRequest(fmt.Sprintf("order 不认识: %q (可选 %s)", order, joinOrders(c.orders)))
		}
	}
	if !slices.Contains(c.orders, order) {
		return nil, shared.BadRequest(fmt.Sprintf("%s 不能按 %s 排 (可选 %s)", mt, order, joinOrders(c.orders)))
	}
	out.Sort = sortOf(order)

	tags := deref(in.TagIds)
	if len(tags) > maxFacetTags {
		return nil, shared.BadRequest(fmt.Sprintf("tagIds 最多 %d 个, 收到 %d 个", maxFacetTags, len(tags)))
	}
	if len(tags) > 0 && isTrue(in.NoTags) {
		return nil, shared.BadRequest("tagIds 与 noTags 不能同时给")
	}
	out.TagIds, out.NoTags = tags, isTrue(in.NoTags)

	years, err := c.yearsOf(mt, deref(in.Years), deref(in.Decades), isTrue(in.YearUnknown))
	if err != nil {
		return nil, err
	}
	out.Years, out.YearUnknown = years, isTrue(in.YearUnknown)

	if in.Facet != nil {
		dim, value, err := c.facetOf(mt, *in.Facet)
		if err != nil {
			return nil, err
		}
		out.Dim, out.Value = dim, value
	}
	return out, nil
}

// yearsOf 校验年份条件并给出下游的年份清单 (年代已展开)。
func (c filterCaps) yearsOf(mt api.MediaType, years, decades []int, unknown bool) ([]int32, error) {
	if c.years == yearsNone {
		if len(years) > 0 || len(decades) > 0 || unknown {
			return nil, shared.BadRequest(fmt.Sprintf("%s 不能按年份筛 (years / decades / yearUnknown 都不收)", mt))
		}
		return nil, nil
	}
	if unknown && (len(years) > 0 || len(decades) > 0) {
		return nil, shared.BadRequest("years / decades 与 yearUnknown 不能同时给")
	}
	var out []int32
	switch c.years {
	case yearsByYear:
		if len(decades) > 0 {
			return nil, shared.BadRequest(fmt.Sprintf("%s 按单年筛, 用 years (不收 decades)", mt))
		}
		if len(years) > maxFilterYears {
			return nil, shared.BadRequest(fmt.Sprintf("years 最多 %d 个, 收到 %d 个", maxFilterYears, len(years)))
		}
		for _, y := range years {
			if y < 1 || y > 9999 {
				return nil, shared.BadRequest(fmt.Sprintf("年份不合法: %d", y))
			}
			out = append(out, int32(y))
		}
	case yearsByDecade:
		if len(years) > 0 {
			return nil, shared.BadRequest(fmt.Sprintf("%s 按年代筛, 用 decades (不收 years)", mt))
		}
		if len(decades) > maxFilterDecades {
			return nil, shared.BadRequest(fmt.Sprintf("decades 最多 %d 个, 收到 %d 个", maxFilterDecades, len(decades)))
		}
		for _, d := range decades {
			if d < 1 || d > 9990 || d%10 != 0 {
				return nil, shared.BadRequest(fmt.Sprintf("年代应是 10 的整数倍的起始年 (如 1990), 收到 %d", d))
			}
			for y := d; y < d+10; y++ {
				out = append(out, int32(y))
			}
		}
	}
	return out, nil
}

// facetOf 校验维度条件, 翻成下游维度 (与 top-facets / by-facet 同一张 topFacetDim 表)。
func (c filterCaps) facetOf(mt api.MediaType, f api.BrowseFacetFilter) (facetv1.Dim, string, error) {
	if !f.Field.Valid() {
		return 0, "", shared.BadRequest(fmt.Sprintf("facet.field 不认识: %q (可选 %s)", f.Field, joinFields(c.facets)))
	}
	if !slices.Contains(c.facets, f.Field) {
		return 0, "", shared.BadRequest(fmt.Sprintf("%s 不能按 %s 筛 (可选 %s)", mt, f.Field, joinFields(c.facets)))
	}
	if strings.TrimSpace(f.Value) == "" || len(f.Value) > maxFilterValue {
		return 0, "", shared.BadRequest(fmt.Sprintf("facet.value 不能为空, 最长 %d 字节", maxFilterValue))
	}
	dim, ok := topFacetDim(mt, f.Field)
	if !ok {
		// 表与 topFacetDim 的对应由测试守着; 走到这里是表写错了, 按不支持处理。
		return 0, "", errFacetUnsupported(mt, f.Field)
	}
	return dim, f.Value, nil
}

// options 由下游的计数拼出筛选项 (纯函数)。names 是 tag id → 名字, 取不到的是空串。
func (c filterCaps) options(mt api.MediaType, counts *facetv1.FilterCounts, names map[int64]string) api.BrowseFilterOptions {
	out := api.BrowseFilterOptions{
		MediaType:     mt,
		Orders:        make([]api.BrowseOrderOption, 0, len(c.orders)),
		Tags:          make([]api.BrowseTagOption, 0, len(counts.GetTags())),
		UntaggedCount: int(counts.GetUntaggedCount()),
		Facets:        make([]api.BrowseFacetOption, 0, len(c.facets)),
	}
	for _, o := range c.orders {
		out.Orders = append(out.Orders, api.BrowseOrderOption{Key: o, Label: browseOrderLabels[o]})
	}
	for _, t := range counts.GetTags() {
		if t.GetCount() > 0 {
			out.Tags = append(out.Tags, api.BrowseTagOption{Id: t.GetTagId(), Name: names[t.GetTagId()], Count: int(t.GetCount())})
		}
	}
	if c.years != yearsNone {
		out.Years = c.yearOptions(counts)
	}
	for _, f := range c.facets {
		out.Facets = append(out.Facets, api.BrowseFacetOption{
			Field: f, Label: filterFacetLabelOf(mt, f), Selection: api.BrowseFacetOptionSelectionSingle,
		})
	}
	return out
}

// yearOptions 年份或年代的部数 (升序, 只列有作品的)。年代 = 这十年各年部数之和, 与请求里年代的展开同一个规则。
func (c filterCaps) yearOptions(counts *facetv1.FilterCounts) *api.BrowseYearOptions {
	unit := api.BrowseYearOptionsUnitYear
	if c.years == yearsByDecade {
		unit = api.BrowseYearOptionsUnitDecade
	}
	items := []api.BrowseYearOption{}
	for _, y := range counts.GetYears() {
		v, n := int(y.GetYear()), int(y.GetCount())
		if v <= 0 || n <= 0 {
			continue
		}
		if c.years == yearsByDecade {
			v = decadeOf(v)
		}
		if k := len(items) - 1; k >= 0 && items[k].Value == v {
			items[k].Count += n
			continue
		}
		items = append(items, api.BrowseYearOption{Value: v, Count: n})
	}
	return &api.BrowseYearOptions{Unit: unit, Items: items, UnknownYearCount: int(counts.GetUnknownYearCount())}
}

// decadeOf 年份所在年代的起始年 (1997 → 1990)。
func decadeOf(year int) int { return year - year%10 }

func sortOf(o api.BrowseOrder) facetv1.Sort {
	switch o {
	case api.BrowseOrderReleaseDesc:
		return facetv1.Sort_SORT_RELEASE_DESC
	case api.BrowseOrderRatingDesc:
		return facetv1.Sort_SORT_RATING_DESC
	default:
		return facetv1.Sort_SORT_ADDED_DESC
	}
}

func joinOrders(os []api.BrowseOrder) string {
	parts := make([]string, 0, len(os))
	for _, o := range os {
		parts = append(parts, string(o))
	}
	return strings.Join(parts, " / ")
}

func joinFields(fs []api.FacetField) string {
	parts := make([]string, 0, len(fs))
	for _, f := range fs {
		parts = append(parts, string(f))
	}
	return strings.Join(parts, " / ")
}

func deref[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}

func isTrue(b *bool) bool { return b != nil && *b }
