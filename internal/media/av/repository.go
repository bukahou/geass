package av

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/namelist"

	"gorm.io/gorm"
)

// Repository 封装 av 资源的数据访问。13 个方法 (跟 drama 13 个比, 删 2 个 ListByCountry/CountryAndTags, 加 GetByCode/ListByActress/ListByMaker)。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*AV, error)
	GetByCode(ctx context.Context, code string) (*AV, error) // av 独有, UNIQUE 索引查询
	ListByIDs(ctx context.Context, ids []int64) ([]*AV, error)

	ListAll(ctx context.Context, offset, limit int) ([]*AV, int64, error)
	// ListByActress / ListByMaker / ListBySeries: tagIDs 非空时再按标签 AND 筛。
	ListByActress(ctx context.Context, actress string, tagIDs []int64, offset, limit int) ([]*AV, int64, error)
	ListByMaker(ctx context.Context, maker string, tagIDs []int64, offset, limit int) ([]*AV, int64, error)
	ListBySeries(ctx context.Context, series string, tagIDs []int64, offset, limit int) ([]*AV, int64, error)
	// ListByLabel 品牌按字节精确匹配 (见 dimColumns), 最新发布在前; tagIDs 非空时再按标签 AND 筛。
	ListByLabel(ctx context.Context, label string, tagIDs []int64, offset, limit int) ([]*AV, int64, error)
	ListByYear(ctx context.Context, year string, offset, limit int) ([]*AV, int64, error)

	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*AV, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*AV, int64, error)

	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*AV, int64, error)
	// Query 全维度可组合筛选 (重构统一入口): 按非空字段动态叠加 AND 条件。
	Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*AV, int64, error)
	ListTagIDsByAVID(ctx context.Context, avID int64) ([]int64, error)

	// ListUsedTagIDs 取所有被【至少一部 av 关联】过的 tag_id (去重)。题材筛选器用。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListActresses 取所有 av 的演员名 (去重)。演员筛选器用。
	ListActresses(ctx context.Context) ([]string, error)
	// ListUsedTagCountsWithPick 在用标签 + 作品数 (口径同 shared.ListUsedTagCounts), 每个标签再带最新发布那部的 id (配图用)。
	ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error)
	// ListFacetWorks 维度统计的素材: 这一维度有值的全部作品的窄行, 最新发布在前。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error)
	// ListByFilter 组合筛选 (条件见 filterSource, 维度匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*AV, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)
	// ListSummaryWorks 匹配 value 的全部作品的窄行 (条件与 ListBy<维度> 相同)。
	ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error)
	// TagCountsOfIDs 这些作品身上的标签 + 作品数 (count DESC, tag_id ASC)。
	TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error)
	// ListSummaryWorksByTags 题材维度的说明素材: 同时含全部 tagIDs 的作品 (条件与 ListByTagIDs 相同)。
	ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error)
	// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)
	// ListUsedX 取主表筛选维度在用值 (去重排序), 喂前端筛选下拉。
	ListUsedMakers(ctx context.Context) ([]string, error)
	ListUsedYears(ctx context.Context) ([]string, error)

	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// defaultOrder 列表的默认排序: 发布日倒序, 同一天按 id 倒序; 发布日为空的沉底。
//
// ⛔ 第二键 id DESC 不可省 (见 shared.StableOrder 的注释): 同一天发布的作品很多
// (2026-11-09 prod: AV 659 部只有 403 个不同日期), 只按一列排时同值行顺序任意,
// 翻页会跳行或重复, 且零报错。
var defaultOrder = shared.StableOrder(string(OrderByReleaseDate))

// seriesOrder 系列内的顺序: 发行日正序 (av 没有卷号), 发行日为空的排最后, 同日按 id 正序。
const seriesOrder = "release_date IS NULL, release_date ASC, id ASC"

// dimColumns 各维度落在哪一列、怎么匹配 —— ListBy<维度>、维度统计、维度页说明共用这一份。
//
// ⚠️ actress / maker 是 LIKE 包含 (沿用既有口径); 计数按拆开后的整名, 两者只在一个名字是另一个名字的子串时不同。
// ⭐ series 是精确匹配: 系列名是数据源给的完整串, devdb 实测有 2 组系列名互为子串。
// ⭐ label 按字节精确匹配: 品牌名也有互为子串的; 且有只差大小写的两种写法, 而列的排序规则不分大小写 ——
// 计数按原串分组, 匹配也必须按原串, 排名上的部数才等于列表总数。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimActress: {Column: "actress", Match: shared.MatchContains, Sep: namelist.Comma, Person: true},
	shared.DimMaker:   {Column: "maker", Match: shared.MatchContains},
	shared.DimSeries:  {Column: "series", Match: shared.MatchExact},
	shared.DimLabel:   {Column: "label", Match: shared.MatchExactBinary},
}

// facetSource 维度统计的取数列: 配图是封面, 新的 = 最新发布。
var facetSource = shared.FacetSource{
	Table: "av", CoverExpr: "cover_url", YearExpr: "YEAR(release_date)",
	VolumeExpr: "0", MakerExpr: "maker", OrderExpr: defaultOrder,
	// 最近更新按发布日 (发行日来自片商, 靠得住)。
	LatestExpr: "release_date",
}

// summarySource 维度页说明的取数列: 厂牌是 maker, 一起出演的人从 actress 拆。
var summarySource = shared.SummarySource{
	Table: "av", IDColumn: "id", YearExpr: "YEAR(release_date)",
	MakerExpr: "maker", CastExpr: "actress", CastSep: namelist.Comma,
	TagTable: "av_tags", TagFK: "av_id",
}

// keywordWhere 搜索的匹配列: 番号 / 片名 / 主演 / 系列 / 厂牌 (SearchByKeyword 与 Query 共用)。
func keywordWhere(q *gorm.DB, keyword string) *gorm.DB {
	p := shared.LikeContains(keyword)
	return q.Where("code LIKE ? OR title LIKE ? OR actress LIKE ? OR series LIKE ? OR maker LIKE ?", p, p, p, p, p)
}

// listByDim 维度筛选的分页模板: 维度条件 + 可选的标签 AND。
func (r *repository) listByDim(ctx context.Context, dim shared.FacetDim, value string, tagIDs []int64, order string, offset, limit int) ([]*AV, int64, error) {
	base := dimColumns[dim].Where(r.db.WithContext(ctx).Model(&AV{}), value)
	base = shared.WhereHasAllTags(base, r.db, "av_tags", "av_id", "id", tagIDs)
	return r.listAndCount(base, offset, limit, order)
}

// ============ 单条查询 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*AV, error) {
	var a AV

	query := r.db.WithContext(ctx).Where("id = ?", id)
	err := query.Take(&a).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// GetByCode 用 UNIQUE 索引精确查询, 业务最高频入口。
func (r *repository) GetByCode(ctx context.Context, code string) (*AV, error) {
	var a AV

	query := r.db.WithContext(ctx).Where("code = ?", code)
	err := query.Take(&a).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*AV, error) {
	if len(ids) == 0 {
		return []*AV{}, nil
	}

	var items []*AV

	query := r.db.WithContext(ctx).Where("id IN ?", ids)
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).Model(&AV{})

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByActress(ctx context.Context, actress string, tagIDs []int64, offset, limit int) ([]*AV, int64, error) {
	return r.listByDim(ctx, shared.DimActress, actress, tagIDs, defaultOrder, offset, limit)
}

func (r *repository) ListByMaker(ctx context.Context, maker string, tagIDs []int64, offset, limit int) ([]*AV, int64, error) {
	return r.listByDim(ctx, shared.DimMaker, maker, tagIDs, defaultOrder, offset, limit)
}

func (r *repository) ListBySeries(ctx context.Context, series string, tagIDs []int64, offset, limit int) ([]*AV, int64, error) {
	return r.listByDim(ctx, shared.DimSeries, series, tagIDs, seriesOrder, offset, limit)
}

func (r *repository) ListByLabel(ctx context.Context, label string, tagIDs []int64, offset, limit int) ([]*AV, int64, error) {
	return r.listByDim(ctx, shared.DimLabel, label, tagIDs, defaultOrder, offset, limit)
}

func (r *repository) ListByYear(ctx context.Context, year string, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("YEAR(release_date) = ?", year)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*AV, int64, error) {
	base := keywordWhere(r.db.WithContext(ctx).Model(&AV{}), keyword)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).Model(&AV{})

	items, total, err := r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ============ Tag 关联筛选 ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*AV, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	subQuery := r.db.Table("av_tags").
		Select("av_id").
		Where("tag_id IN ?", tagIDs).
		Group("av_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("id IN (?)", subQuery)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// QueryFilter 是 Query 的可组合筛选条件 (所有字段可选, 零值=不加该条件)。
type QueryFilter struct {
	TagIDs  []int64    // AND: 同时含全部 tag
	Actress string     // actress 模糊
	Maker   string     // maker 模糊
	Year    string     // YEAR(release_date) 精确
	Keyword string     // 与 SearchByKeyword 同一组列模糊 (keywordWhere)
	OrderBy OrderField // 排序 (空=release_date)
}

// Query 按 QueryFilter 非空字段动态拼 WHERE (AND 组合)。
// 各维度跟对应 ListByX 同列同匹配 (actress/maker 模糊 / year YEAR() 精确 /
// keyword code/title/actress 三列 OR / tag AND 子查询)。
func (r *repository) Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).Model(&AV{})

	if f.Actress != "" {
		base = base.Where("actress LIKE ?", shared.LikeContains(f.Actress))
	}
	if f.Maker != "" {
		base = base.Where("maker LIKE ?", shared.LikeContains(f.Maker))
	}
	if f.Year != "" {
		base = base.Where("YEAR(release_date) = ?", f.Year)
	}
	if f.Keyword != "" {
		base = keywordWhere(base, f.Keyword)
	}
	if len(f.TagIDs) > 0 {
		subQuery := r.db.Table("av_tags").
			Select("av_id").
			Where("tag_id IN ?", f.TagIDs).
			Group("av_id").
			Having("COUNT(DISTINCT tag_id) = ?", len(f.TagIDs))
		base = base.Where("id IN (?)", subQuery)
	}

	order := defaultOrder
	if f.OrderBy != "" {
		order = shared.StableOrder(string(f.OrderBy))
	}
	return r.listAndCount(base, offset, limit, order)
}

// ============ 关联查询 (Tag ID) ============

func (r *repository) ListTagIDsByAVID(ctx context.Context, avID int64) ([]int64, error) {
	var ids []int64

	query := r.db.WithContext(ctx).
		Table("av_tags").
		Where("av_id = ?", avID)
	err := query.Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 返回所有【至少被一部 av 关联】的 tag_id (去重)。
// 只扫 av_tags 关联表 (覆盖索引), 不碰 av 主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("av_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListActresses 返回所有 av 的演员名 (去重)。
// 走 av 主表 actress 列 (有索引), 替代前端空 stub。实际数据无逗号分隔多演员,
// DISTINCT 直接得演员; 若将来出现逗号分隔, 需在 service 层 split。
func (r *repository) ListActresses(ctx context.Context) ([]string, error) {
	var actresses []string
	err := r.db.WithContext(ctx).
		Model(&AV{}).
		Distinct("actress").
		Pluck("actress", &actresses).Error
	if err != nil {
		return nil, err
	}
	return actresses, nil
}

// ListUsedMakers 取 av 在用厂牌 (去重排序)。
func (r *repository) ListUsedMakers(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&AV{}).
		Where("maker IS NOT NULL AND maker <> ''").
		Distinct("maker").
		Order("maker").
		Pluck("maker", &out).Error
	return out, err
}

// ListUsedYears 取 av 在用年份 (YEAR(release_date) 去重降序)。
func (r *repository) ListUsedYears(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&AV{}).
		Where("release_date IS NOT NULL").
		Distinct("YEAR(release_date)").
		Order("YEAR(release_date) DESC").
		Pluck("YEAR(release_date)", &out).Error
	return out, err
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("id = ?", id)

	return query.UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (跨方法复用的分页模板) ============

func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*AV, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时, 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*AV
	var total int64

	// 第 1 次 SQL: 总数 (复用 base 的 WHERE 条件)
	countErr := base.Session(&gorm.Session{}).Count(&total).Error
	if countErr != nil {
		return nil, 0, countErr
	}

	// 第 2 次 SQL: 当前页 (复用 base + Order/Offset/Limit)
	findErr := base.Session(&gorm.Session{}).
		Order(order).
		Offset(offset).
		Limit(limit).
		Find(&items).Error
	if findErr != nil {
		return nil, 0, findErr
	}

	return items, total, nil
}

// ListUsedTagCountsWithPick 见接口注释。挑的是最新发布 (同日 id 最大) 那部。
func (r *repository) ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error) {
	return shared.ListUsedTagCountsWithPick(ctx, r.db, shared.TagPickSource{
		JoinTable: "av_tags", MediaTable: "av", MediaFK: "av_id",
		OrderExpr: "m.release_date DESC, m.id DESC",
	}, limit)
}

// ListFacetWorks 见接口注释。不支持的维度返回 shared.ErrDimUnsupported。
func (r *repository) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListFacetWorks(ctx, r.db, facetSource, col)
}

// ListSummaryWorks 见接口注释。
func (r *repository) ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListSummaryWorks(ctx, r.db, summarySource, col, value)
}

// TagCountsOfIDs 见接口注释。
func (r *repository) TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error) {
	return shared.TagCountsOfIDs(ctx, r.db, summarySource.TagTable, summarySource.TagFK, ids, exclude, limit)
}

// ListSummaryWorksByTags 见接口注释。
func (r *repository) ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error) {
	return shared.ListSummaryWorksByTags(ctx, r.db, summarySource, tagIDs)
}

// ListReleaseYearCounts 见接口注释。
func (r *repository) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return shared.ListReleaseYearCounts(ctx, r.db, "av")
}

// ============ 组合筛选 ============

// filterSource 组合筛选的表与列 (没有评分列)。⛔ 全是常量 —— 会拼进 SQL。
var filterSource = shared.FilterSource{Table: "av", TagTable: "av_tags", TagFK: "av_id", Rating: false}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*AV, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&AV{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}
