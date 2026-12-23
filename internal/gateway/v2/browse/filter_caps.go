package browse

import (
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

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
	// facets 可选维度 (显示顺序); 每个都必须有 filterFacetDim (取值清单走 top-facets, 匹配走同一个下游维度)。
	// ⭐ 详情页可点的维度必须都在这里 (detail 包的测试按 FilterFacetFields 核对)。
	facets []api.FacetField
	// completion 能按完结状态筛 (下游表有 is_completed 列)。
	completion bool
}

// browseFilterCaps 组合筛选每类开放什么 —— 唯一一份: /query (含 anime 的 /browse/anime/query) 的校验与
// /filter-options 的输出都读它 (测试逐个核对)。
//
// ⭐ 不在表里的类型 /query 与 /filter-options 都 400。
// ⭐ 发行日靠不住的类型 (shared.ReleaseDateReliable) 不给年份筛选、不给发布排序。
//
//mediatype:except album song voice -- 音乐没有组合筛选, 音声走 /browse/voice/query
var browseFilterCaps = map[api.MediaType]filterCaps{
	api.MediaTypeAnime: {
		orders:     []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc, api.BrowseOrderRatingDesc},
		years:      yearsByYear,
		facets:     []api.FacetField{api.FacetFieldStudio},
		completion: true,
	},
	api.MediaTypeMovie: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc, api.BrowseOrderRatingDesc},
		years:  yearsByDecade,
		facets: []api.FacetField{api.FacetFieldDirector, api.FacetFieldActor, api.FacetFieldCountry},
	},
	api.MediaTypeDrama: {
		orders:     []api.BrowseOrder{api.BrowseOrderAddedDesc, api.BrowseOrderReleaseDesc, api.BrowseOrderRatingDesc},
		years:      yearsByYear,
		facets:     []api.FacetField{api.FacetFieldCountry},
		completion: true,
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
	// clip 不给维度: 出演几乎都是同一个人, 按它筛没有区分度 (作品页也因此不出出演; by-facet 照旧收)。
	api.MediaTypeClip: {
		orders: []api.BrowseOrder{api.BrowseOrderAddedDesc},
		years:  yearsNone,
	},
}

// completionOptions 完结状态的两个选项 (顺序即显示顺序); 名字与 Web 的筛选条相同。
var completionOptions = []struct {
	completed bool
	label     string
}{
	{true, "已完结"},
	{false, "连载中"},
}

// browseOrderLabels 排序的中文名。
var browseOrderLabels = map[api.BrowseOrder]string{
	api.BrowseOrderAddedDesc:   "最新入库",
	api.BrowseOrderReleaseDesc: "最新发布",
	api.BrowseOrderRatingDesc:  "评分最高",
}

// 组合筛选请求的数量上限 (与契约的 maxItems / maxLength 相同)。
const (
	maxFilterYears   = 50
	maxFilterDecades = 20
	maxFilterFacets  = 8
	maxFilterValue   = 255
)

// filterCapsOf 这一类的组合筛选能力; 表外的类型 400。
func filterCapsOf(mt api.MediaType) (filterCaps, error) {
	c, ok := browseFilterCaps[mt]
	if !ok {
		return filterCaps{}, shared.BadRequest(fmt.Sprintf("%s 没有组合筛选 (支持 anime / movie / drama / av / uraanime / threed / clip)", mt))
	}
	return c, nil
}

// FilterFacetFields 这一类的组合筛选收哪些维度 (browseFilterCaps 的 facets, 显示顺序); 没有组合筛选的类型 ok = false。
// 给别的包核对「可点的维度都能带进组合筛选」用 (详情页的测试), ⛔ 不另抄一份清单。
func FilterFacetFields(mt api.MediaType) ([]api.FacetField, bool) {
	c, ok := browseFilterCaps[mt]
	return slices.Clone(c.facets), ok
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

	if out.Facets, err = c.facetsOf(mt, deref(in.Facets)); err != nil {
		return nil, err
	}

	if in.IsCompleted != nil {
		if !c.completion {
			return nil, shared.BadRequest(fmt.Sprintf("%s 不能按完结状态筛 (isCompleted 只有 anime / drama 收)", mt))
		}
		v := *in.IsCompleted
		out.IsCompleted = &v
	}
	return out, nil
}

// queryKey 这一次查询的规范串 (端点 + 归一化后的下游条件), 交给 shared.StrictPageParams 算翻页游标里的查询摘要。
//
// scope 区分端点: /query 用类型名本身 (string(mt)), 系列合并列表用 seriesQueryScope —— 同一组条件在两个端点上
// 一页的项不是同一种东西, 游标不能互通。
//
// 归一化 = 只要是同一个结果集就是同一个串:
//   - 用 filterOf 翻好的下游条件 (不给 order 与给默认排序、studios[X] 与 facets[{studio:X}]、年代与展开后的年份都已一致)
//   - tagIds (全部 AND)、years (任一 OR) 排序去重: 顺序与重复不改变结果
//   - facets (全部 AND, 同一维度只有一个) 按维度排序: 顺序不改变结果
//
// ⚠️ 只用来比对, ⛔ 不从游标里读回条件。
func queryKey(scope string, f *facetv1.Filter) (string, error) {
	n := proto.Clone(f).(*facetv1.Filter)
	slices.Sort(n.TagIds)
	n.TagIds = slices.Compact(n.TagIds)
	slices.Sort(n.Years)
	n.Years = slices.Compact(n.Years)
	slices.SortFunc(n.Facets, func(a, b *facetv1.FacetCondition) int {
		if a.GetDim() != b.GetDim() {
			return int(a.GetDim()) - int(b.GetDim())
		}
		return strings.Compare(a.GetValue(), b.GetValue())
	})
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(n)
	if err != nil {
		return "", fmt.Errorf("算查询摘要失败: %w", err)
	}
	return scope + "|" + string(b), nil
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

// facetsOf 校验维度条件列表, 翻成下游的条件 (顺序同请求; 归一化在 queryKey)。
// 不同维度 AND; 同一维度出现两次 → 400 (一个维度只选一个值, ⛔ 不静默取一个)。
func (c filterCaps) facetsOf(mt api.MediaType, fs []api.BrowseFacetFilter) ([]*facetv1.FacetCondition, error) {
	if len(fs) > maxFilterFacets {
		return nil, shared.BadRequest(fmt.Sprintf("facets 最多 %d 个, 收到 %d 个", maxFilterFacets, len(fs)))
	}
	out := make([]*facetv1.FacetCondition, 0, len(fs))
	seen := make(map[api.FacetField]bool, len(fs))
	for _, f := range fs {
		dim, value, err := c.facetOf(mt, f)
		if err != nil {
			return nil, err
		}
		if seen[f.Field] {
			return nil, shared.BadRequest(fmt.Sprintf("facets 里 %s 出现了不止一次 (一个维度只能选一个值)", f.Field))
		}
		seen[f.Field] = true
		out = append(out, &facetv1.FacetCondition{Dim: dim, Value: value})
	}
	return out, nil
}

// facetOf 校验一个维度条件, 翻成下游维度 (与 top-facets / by-facet 同一张 topFacetDim 表)。
func (c filterCaps) facetOf(mt api.MediaType, f api.BrowseFacetFilter) (facetv1.Dim, string, error) {
	if !f.Field.Valid() {
		return 0, "", shared.BadRequest(fmt.Sprintf("facets[].field 不认识: %q (可选 %s)", f.Field, joinFields(c.facets)))
	}
	if !slices.Contains(c.facets, f.Field) {
		return 0, "", shared.BadRequest(fmt.Sprintf("%s 不能按 %s 筛 (可选 %s)", mt, f.Field, joinFields(c.facets)))
	}
	if strings.TrimSpace(f.Value) == "" || len(f.Value) > maxFilterValue {
		return 0, "", shared.BadRequest(fmt.Sprintf("facets[].value 不能为空, 最长 %d 字节", maxFilterValue))
	}
	dim, ok := filterFacetDim(mt, f.Field)
	if !ok {
		// 表与 topFacetDim 的对应由测试守着; 走到这里是表写错了, 按不支持处理。
		return 0, "", errFacetUnsupported(mt, f.Field)
	}
	return dim, f.Value, nil
}

// filterFacetDim 组合筛选的维度 → 下游维度: 与 top-facets 同一张表 (topFacetDim)。
// 唯一例外 anime + studio: 它的排名走 ListTopStudios (不在表里), 筛选用下游的 DIM_STUDIO (匹配同 ListByStudio)。
func filterFacetDim(mt api.MediaType, f api.FacetField) (facetv1.Dim, bool) {
	if mt == api.MediaTypeAnime && f == api.FacetFieldStudio {
		return facetv1.Dim_DIM_STUDIO, true
	}
	return topFacetDim(mt, f)
}

// options 由下游的计数拼出筛选项 (纯函数)。names 是 tag id → 名字, 取不到的是空串;
// valueCounts 是各个可选维度的取值个数 (facetValueCount)。
// 这一类能按完结状态筛而下游没给完结 / 连载的部数、或缺某个维度的取值个数时返回错误 (⛔ 不当成 0)。
func (c filterCaps) options(mt api.MediaType, counts *facetv1.FilterCounts, names map[int64]string, valueCounts map[api.FacetField]int) (api.BrowseFilterOptions, error) {
	out := api.BrowseFilterOptions{
		MediaType:     mt,
		Orders:        make([]api.BrowseOrderOption, 0, len(c.orders)),
		Tags:          make([]api.BrowseTagOption, 0, len(counts.GetTags())),
		UntaggedCount: int(counts.GetUntaggedCount()),
		Facets:        make([]api.BrowseFacetOption, 0, len(c.facets)),
	}
	if c.completion {
		if counts.CompletedCount == nil || counts.OngoingCount == nil {
			return api.BrowseFilterOptions{}, fmt.Errorf("%s 的筛选项缺完结 / 连载的部数 (下游没给)", mt)
		}
		items := make([]api.BrowseCompletionOption, 0, len(completionOptions))
		for _, o := range completionOptions {
			n := counts.GetOngoingCount()
			if o.completed {
				n = counts.GetCompletedCount()
			}
			items = append(items, api.BrowseCompletionOption{IsCompleted: o.completed, Label: o.label, Count: int(n)})
		}
		out.Completion = &items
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
		n, ok := valueCounts[f]
		if !ok {
			return api.BrowseFilterOptions{}, fmt.Errorf("%s 的筛选项缺维度 %s 的取值个数", mt, f)
		}
		out.Facets = append(out.Facets, api.BrowseFacetOption{
			Field: f, Label: shared.FacetLabel(mt, f), Selection: api.BrowseFacetSelectionSingle,
			ValueCount: n, MeasureWord: shared.FacetMeasureWord(mt, f),
		})
	}
	return out, nil
}

// yearOptions 年份或年代的部数 (从新到旧, 只列有作品的)。年代 = 这十年各年部数之和, 与请求里年代的展开同一个规则。
// 先按值汇总再排序, 不依赖下游给的年份顺序。
func (c filterCaps) yearOptions(counts *facetv1.FilterCounts) *api.BrowseYearOptions {
	unit := api.BrowseYearUnitYear
	if c.years == yearsByDecade {
		unit = api.BrowseYearUnitDecade
	}
	sum := map[int]int{}
	for _, y := range counts.GetYears() {
		v, n := int(y.GetYear()), int(y.GetCount())
		if v <= 0 || n <= 0 {
			continue
		}
		if c.years == yearsByDecade {
			v = decadeOf(v)
		}
		sum[v] += n
	}
	items := make([]api.BrowseYearOption, 0, len(sum))
	for v, n := range sum {
		items = append(items, api.BrowseYearOption{Value: v, Count: n})
	}
	slices.SortFunc(items, func(a, b api.BrowseYearOption) int { return b.Value - a.Value })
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
