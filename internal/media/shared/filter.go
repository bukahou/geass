package shared

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"gorm.io/gorm"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
)

// ===== 组合筛选 (ListByFilter / GetFilterCounts) =====
//
// 各类型的仓储只给 FilterSource 与自己的 dimColumns, 条件拼装、排序、各选项计数都在这里 ——
// ⭐ 计数与列表用同一组条件函数, 筛选项上的「12 部」与点进去的总数因此一致。

// FilterSort 组合筛选的排序。
type FilterSort int

const (
	// SortAdded 入库倒序。
	SortAdded FilterSort = iota + 1
	// SortReleased 发布倒序; release_date 为空的在 DESC 下排在最后 (MySQL / TiDB 的 NULL 序)。
	SortReleased
	// SortRating 评分倒序; 只有 FilterSource.Rating 的表能用。
	SortRating
)

// Filter 组合筛选条件, 全部 AND。零值字段 = 不加这个条件 (Sort 除外, 必须给)。
type Filter struct {
	Sort   FilterSort
	TagIDs []int64
	// NoTags 一个题材都没挂 (关联表里没有行); 与 TagIDs 互斥。
	NoTags bool
	// Years 发行年之一; 与 YearUnknown 互斥。
	Years []int
	// YearUnknown release_date 为空; 与 Years 互斥。
	YearUnknown bool
	// Facets 维度值, 全部 AND; 每一项的匹配同 ListBy<维度> (dimColumns)。空 = 不按维度筛; 同一维度只能出现一次。
	Facets []FacetCond
	// Completed 完结状态 (true 已完结 / false 连载中); nil = 不加这个条件。只有 FilterSource.Completion 的表能用。
	Completed *bool
	// unknownFields 契约的条件里有本服务不认识的字段 (调用方与本服务的契约版本不一致); Validate 判为不合法。
	unknownFields bool
}

// FacetCond 一个维度值。
type FacetCond struct {
	Dim   FacetDim
	Value string
}

// FilterSource 一张表做组合筛选要用的表与列。⛔ 全部拼进 SQL, 只能由各仓储用常量给出。
type FilterSource struct {
	Table string
	// TagTable / TagFK 标签关联表与它指向主表的外键列。
	TagTable string
	TagFK    string
	// Rating 主表有评分列 (rating), 才能按评分排。
	Rating bool
	// Completion 主表有完结状态列 (is_completed), 才能按完结状态筛、才有完结 / 连载的部数。
	Completion bool
}

// ErrFilterInvalid 组合筛选条件不成立 (矛盾、本类没有的排序 / 维度、缺排序), api 层映射成 InvalidArgument。
var ErrFilterInvalid = errors.New("组合筛选条件不合法")

func filterInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFilterInvalid, fmt.Sprintf(format, args...))
}

// releaseYearExpr 发行年。计数 (按年分组) 与筛选 (年份之一) 共用这一个表达式。
// ⭐ release_date 是 DATE 列, YEAR() 不受会话时区影响。
const releaseYearExpr = "YEAR(release_date)"

// Validate 判这组条件在这张表上做不做得到; 做不到返回 ErrFilterInvalid / ErrDimUnsupported (都映射成 InvalidArgument)。
//
// ⛔ 矛盾的组合不静默取一边: 「既要有这些题材又要一个都没有」是调用方的错, 不是空结果。
func (src FilterSource) Validate(cols map[FacetDim]DimColumn, f Filter) error {
	switch f.Sort {
	case SortAdded, SortReleased:
	case SortRating:
		if !src.Rating {
			return filterInvalid("%s 没有评分, 不能按评分排", src.Table)
		}
	default:
		return filterInvalid("缺少排序")
	}
	if f.NoTags && len(f.TagIDs) > 0 {
		return filterInvalid("「指定题材」与「没有题材」不能同时给")
	}
	if f.YearUnknown && len(f.Years) > 0 {
		return filterInvalid("「指定年份」与「年份未知」不能同时给")
	}
	if f.Completed != nil && !src.Completion {
		return filterInvalid("%s 没有完结状态, 不能按完结 / 连载筛", src.Table)
	}
	if f.unknownFields {
		// ⛔ 不当成没给: 认不出的多半是一个条件 (如旧写法的单个维度值), 忽略它等于静默少一个条件
		return filterInvalid("条件里有本服务不认识的字段 (调用方与本服务的契约版本不一致)")
	}
	seen := make(map[FacetDim]bool, len(f.Facets))
	for _, c := range f.Facets {
		switch {
		case c.Dim == 0:
			return filterInvalid("维度条件缺维度")
		case c.Dim == DimTag:
			return filterInvalid("题材不走维度条件, 用题材 id")
		case seen[c.Dim]:
			return filterInvalid("同一个维度只能给一个值")
		}
		seen[c.Dim] = true
		if _, err := DimColumnOf(cols, c.Dim); err != nil {
			return err
		}
		if c.Value == "" {
			return filterInvalid("维度值不能为空")
		}
	}
	return nil
}

// Where 在 q (主表的查询) 上加 f 的全部条件。调用方先 Validate。
//
// 每个条件与单项接口同一个函数: 题材 WhereHasAllTags (同 ListByTags)、维度 DimColumn.Where (同 ListBy<维度>)。
// ⭐ 全部条件加在同一行上: 多个维度要同一部 (同一卷) 同时满足。
func (src FilterSource) Where(q, db *gorm.DB, cols map[FacetDim]DimColumn, f Filter) *gorm.DB {
	q = WhereHasAllTags(q, db, src.TagTable, src.TagFK, src.Table+".id", f.TagIDs)
	if f.NoTags {
		q = q.Where(src.Table+".id NOT IN (?)", db.Table(src.TagTable).Select(src.TagFK))
	}
	if len(f.Years) > 0 {
		q = q.Where(releaseYearExpr+" IN ?", f.Years)
	}
	if f.YearUnknown {
		q = q.Where("release_date IS NULL")
	}
	for _, c := range f.Facets {
		q = cols[c.Dim].Where(q, c.Value)
	}
	if f.Completed != nil {
		q = q.Where(src.Table+".is_completed = ?", *f.Completed)
	}
	return q
}

// Order 排序子句 (都以 id 倒序作第二键, 见 StableOrder)。调用方先 Validate。
func (src FilterSource) Order(s FilterSort) string {
	switch s {
	case SortReleased:
		return StableOrder("release_date")
	case SortRating:
		return StableOrder("rating")
	default:
		return StableOrder("created_at")
	}
}

// dedupeIDs 去重 (保持首次出现的顺序)。
func dedupeIDs(ids []int64) []int64 {
	if len(ids) < 2 {
		return ids
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// FilterCounts 组合筛选各选项的作品数 (按这一类全部作品算, 不随筛选条件变)。
type FilterCounts struct {
	// Tags 在用题材与作品数 (count DESC, tag_id ASC)。
	Tags []TagCount
	// Untagged 一个题材都没挂的作品数。
	Untagged int
	// Years 各发行年的作品数 (年份升序)。
	Years []YearCount
	// UnknownYear 没有发行日的作品数。
	UnknownYear int
	// Completion 已完结 / 连载中的作品数; 只有 FilterSource.Completion 的表给, 其余为 nil。
	Completion *CompletionCounts
}

// CompletionCounts 已完结 / 连载中各有几部。
type CompletionCounts struct {
	Completed int
	Ongoing   int
}

// CountFilterOptions 一次取齐各选项的作品数 (四条 SQL; 有完结状态的表再加两条)。
//
// ⭐ 每个数都由 Where 的同一个条件算出 (或与它逐行等价):
//   - 题材: 关联表连主表按 tag_id 分组 —— 关联表主键是 (作品, 标签), 一部作品在一个标签下只有一行,
//     与 WhereHasAllTags 只给一个 id 时的集合相同; 连主表是为了不数已删作品留下的关联行
//   - 没有题材 / 年份未知: 直接用 Where 拼的条件数
//   - 各年份: 按 releaseYearExpr 分组, 与 Years 只给一年时的条件相同
//   - 已完结 / 连载中: 直接用 Where 拼的条件数 (is_completed 为 NULL 的两边都不算)
func (src FilterSource) CountFilterOptions(ctx context.Context, db *gorm.DB) (FilterCounts, error) {
	var out FilterCounts
	if err := db.WithContext(ctx).
		Table(src.TagTable + " AS jt").
		Select("jt.tag_id, COUNT(*) AS n").
		Joins("JOIN " + src.Table + " AS m ON m.id = jt." + src.TagFK).
		Group("jt.tag_id").
		Order("n DESC, jt.tag_id ASC").
		Scan(&out.Tags).Error; err != nil {
		return FilterCounts{}, err
	}
	count := func(f Filter) (int, error) {
		var n int64
		err := src.Where(db.WithContext(ctx).Table(src.Table), db, nil, f).Count(&n).Error
		return int(n), err
	}
	var err error
	if out.Untagged, err = count(Filter{NoTags: true}); err != nil {
		return FilterCounts{}, err
	}
	if out.UnknownYear, err = count(Filter{YearUnknown: true}); err != nil {
		return FilterCounts{}, err
	}
	if out.Years, err = ListReleaseYearCounts(ctx, db, src.Table); err != nil {
		return FilterCounts{}, err
	}
	if src.Completion {
		yes, no := true, false
		var c CompletionCounts
		if c.Completed, err = count(Filter{Completed: &yes}); err != nil {
			return FilterCounts{}, err
		}
		if c.Ongoing, err = count(Filter{Completed: &no}); err != nil {
			return FilterCounts{}, err
		}
		out.Completion = &c
	}
	return out, nil
}

// ===== 契约翻译 =====

// FilterFromProto 契约的条件 → 本模块的条件。未指定 / 认不出的排序为 0 (Validate 判为缺少排序);
// 未指定 / 认不出的维度为 0 (Validate 判为缺维度); 带了本服务不认识的字段时 Validate 判为不合法。
func FilterFromProto(f *facetv1.Filter) Filter {
	out := Filter{
		TagIDs:      f.GetTagIds(),
		NoTags:      f.GetNoTags(),
		YearUnknown: f.GetYearUnknown(),
		// optional: 没设时是 nil (不加条件), ⛔ 不用 GetIsCompleted (没设也返回 false)
		Completed:     f.IsCompleted,
		unknownFields: len(f.ProtoReflect().GetUnknown()) > 0,
	}
	for _, c := range f.GetFacets() {
		if len(c.ProtoReflect().GetUnknown()) > 0 {
			out.unknownFields = true
		}
		out.Facets = append(out.Facets, FacetCond{Dim: DimFromProto(c.GetDim()), Value: c.GetValue()})
	}
	switch f.GetSort() {
	case facetv1.Sort_SORT_ADDED_DESC:
		out.Sort = SortAdded
	case facetv1.Sort_SORT_RELEASE_DESC:
		out.Sort = SortReleased
	case facetv1.Sort_SORT_RATING_DESC:
		out.Sort = SortRating
	}
	for _, y := range f.GetYears() {
		out.Years = append(out.Years, int(y))
	}
	return out
}

// FilterCountsToProto 各选项的作品数 → 契约。
func FilterCountsToProto(c FilterCounts) *facetv1.FilterCounts {
	out := &facetv1.FilterCounts{
		Tags:             tagIDCountsToProto(c.Tags),
		UntaggedCount:    int32(c.Untagged),
		Years:            YearCountsToProto(c.Years),
		UnknownYearCount: int32(c.UnknownYear),
	}
	if c.Completion != nil {
		done, ongoing := int32(c.Completion.Completed), int32(c.Completion.Ongoing)
		out.CompletedCount, out.OngoingCount = &done, &ongoing
	}
	return out
}

// FilterRPCError 组合筛选 RPC 的错误映射: 条件不合法 / 不支持的维度 → InvalidArgument, 其余交给 internal。
func FilterRPCError(ctx context.Context, err error, internal func(context.Context, error) error) error {
	if errors.Is(err, ErrFilterInvalid) || errors.Is(err, ErrDimUnsupported) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return internal(ctx, err)
}
