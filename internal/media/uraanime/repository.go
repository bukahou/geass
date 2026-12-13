package uraanime

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 ura_anime 资源的数据访问。12 个方法。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*UraAnime, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*UraAnime, error)

	ListAll(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error)
	// ListBySeries / ListByMaker: tagIDs 非空时再按标签 AND 筛。ListBySeries 按卷号正序。
	ListBySeries(ctx context.Context, series string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error)
	ListByMaker(ctx context.Context, maker string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error)
	// ListByLabel 品牌按字节精确匹配 (见 dimColumns), 最新发布在前; tagIDs 非空时再按标签 AND 筛。
	ListByLabel(ctx context.Context, label string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error)
	ListByYear(ctx context.Context, year string, offset, limit int) ([]*UraAnime, int64, error)

	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*UraAnime, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*UraAnime, int64, error)

	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error)
	// Query 全维度可组合筛选 (重构统一入口): 按非空字段动态叠加 AND 条件。
	Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*UraAnime, int64, error)
	ListTagIDsByUraAnimeID(ctx context.Context, uraAnimeID int64) ([]int64, error)

	// ListUsedTagIDs 取所有被【至少一部 uraanime 关联】过的 tag_id (去重)。题材筛选器用。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCountsWithPick 在用标签 + 作品数 (口径同 shared.ListUsedTagCounts), 每个标签再带最新发布那部的 id (配图用)。
	ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error)
	// ListFacetWorks / ListSummaryWorks / TagCountsOfIDs: 维度统计与维度页说明的素材 (见 av 同名方法)。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error)
	// ListByFilter 组合筛选 (条件见 filterSource, 维度匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*UraAnime, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)
	// ListFilterMatches 组合筛选命中的全部卷 (窄行), 顺序与 ListByFilter 相同; 调用方先 filterSource.Validate。
	// ListSeriesVolumes 有系列名的全部卷 (窄行), 按卷内顺序 (seriesOrder) 排。
	// 两者是系列合并列表的素材。⛔ 不缓存: 与 ListByFilter 同理, 要实时一致。
	ListFilterMatches(ctx context.Context, f shared.Filter) ([]FilterMatch, error)
	ListSeriesVolumes(ctx context.Context) ([]SeriesVolume, error)
	ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error)
	TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error)
	// ListSummaryWorksByTags 题材维度的说明素材: 同时含全部 tagIDs 的作品 (条件与 ListByTagIDs 相同)。
	ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error)
	// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)
	// ListUsedX 取主表筛选维度在用值 (去重排序), 喂前端筛选下拉。
	ListUsedSeries(ctx context.Context) ([]string, error)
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

// ============ 单条查询 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*UraAnime, error) {
	var u UraAnime

	query := r.db.WithContext(ctx).Where("id = ?", id)
	err := query.Take(&u).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*UraAnime, error) {
	if len(ids) == 0 {
		return []*UraAnime{}, nil
	}

	var items []*UraAnime

	query := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids))
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
	base := r.db.WithContext(ctx).Model(&UraAnime{})

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// seriesOrder 卷内顺序: 卷号正序 → 发行日正序 → id 正序; 无卷号 / 无发行日的排在同级最后。
//
// ⭐ 卷内顺序只这一份: ListBySeries (维度页、作品页的「这一系列」) 与系列合并列表 (ListSeriesVolumes:
// 前三卷封面、第一卷) 都用它。
// ⚠️ MySQL / TiDB 的 ASC 把 NULL 排在最前: 两个 IS NULL 键不能省 (库里有系列卷没有卷号)。
const seriesOrder = "volume IS NULL, volume ASC, release_date IS NULL, release_date ASC, id ASC"

// dimColumns 各维度落在哪一列、怎么匹配 —— ListBy<维度>、维度统计、维度页说明共用这一份。
// ⚠️ 两者都是 LIKE 包含 (沿用既有口径); 计数按整串, 只在一个取值是另一个取值的子串时与列表总数不同
// (devdb 实测系列名、制作名都没有这种情况)。
// ⭐ label 按字节精确匹配: 品牌名有互为子串的 (devdb 实测 2 组), LIKE 会混在一起; 列的排序规则不分大小写,
// 而计数按原串分组 —— 匹配也按原串, 排名上的部数才等于列表总数。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimSeries: {Column: "series", Match: shared.MatchContains},
	shared.DimMaker:  {Column: "maker", Match: shared.MatchContains},
	shared.DimLabel:  {Column: "label", Match: shared.MatchExactBinary},
}

// facetSource 维度统计的取数列: 配图是封面, 新的 = 最新发布; 系列项的「制作」取 maker。
var facetSource = shared.FacetSource{
	Table: "ura_anime", CoverExpr: "cover_url", YearExpr: "YEAR(release_date)",
	VolumeExpr: "volume", MakerExpr: "maker", OrderExpr: defaultOrder,
	// 最近更新按发布日 (发行日来自片商, 靠得住; 个别没有发行日的不参与)。
	LatestExpr: "release_date",
}

// summarySource 维度页说明的取数列: 里番没有人名列, 不给「一起出演」。
var summarySource = shared.SummarySource{
	Table: "ura_anime", IDColumn: "id", YearExpr: "YEAR(release_date)",
	MakerExpr: "maker", CastExpr: "''",
	TagTable: "ura_anime_tags", TagFK: "ura_anime_id",
}

// keywordWhere 搜索的匹配列: 标题 / 系列 / 制作 (SearchByKeyword 与 Query 共用)。
func keywordWhere(q *gorm.DB, keyword string) *gorm.DB {
	p := shared.LikeContains(keyword)
	return q.Where("title_jp LIKE ? OR series LIKE ? OR maker LIKE ?", p, p, p)
}

// listByDim 维度筛选的分页模板: 维度条件 + 可选的标签 AND。
func (r *repository) listByDim(ctx context.Context, dim shared.FacetDim, value string, tagIDs []int64, order string, offset, limit int) ([]*UraAnime, int64, error) {
	base := dimColumns[dim].Where(r.db.WithContext(ctx).Model(&UraAnime{}), value)
	base = shared.WhereHasAllTags(base, r.db, "ura_anime_tags", "ura_anime_id", "id", tagIDs)
	return r.listAndCount(base, offset, limit, order)
}

func (r *repository) ListBySeries(ctx context.Context, series string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error) {
	return r.listByDim(ctx, shared.DimSeries, series, tagIDs, seriesOrder, offset, limit)
}

func (r *repository) ListByMaker(ctx context.Context, maker string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error) {
	return r.listByDim(ctx, shared.DimMaker, maker, tagIDs, defaultOrder, offset, limit)
}

func (r *repository) ListByLabel(ctx context.Context, label string, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error) {
	return r.listByDim(ctx, shared.DimLabel, label, tagIDs, defaultOrder, offset, limit)
}

func (r *repository) ListByYear(ctx context.Context, year string, offset, limit int) ([]*UraAnime, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&UraAnime{}).
		Where("YEAR(release_date) = ?", year)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*UraAnime, int64, error) {
	base := keywordWhere(r.db.WithContext(ctx).Model(&UraAnime{}), keyword)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*UraAnime, int64, error) {
	base := r.db.WithContext(ctx).Model(&UraAnime{})

	items, total, err := r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ============ Tag 关联筛选 ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*UraAnime, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	subQuery := r.db.Table("ura_anime_tags").
		Select("ura_anime_id").
		Where("tag_id IN ?", tagIDs).
		Group("ura_anime_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&UraAnime{}).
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
	Series  string     // series 模糊
	Maker   string     // maker 模糊
	Year    string     // YEAR(release_date) 精确
	Keyword string     // title_jp 模糊
	OrderBy OrderField // 排序 (空=release_date)
}

// Query 按 QueryFilter 非空字段动态拼 WHERE (AND 组合)。
func (r *repository) Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*UraAnime, int64, error) {
	base := r.db.WithContext(ctx).Model(&UraAnime{})

	if f.Series != "" {
		base = base.Where("series LIKE ?", shared.LikeContains(f.Series))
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
		subQuery := r.db.Table("ura_anime_tags").
			Select("ura_anime_id").
			Where("tag_id IN ?", f.TagIDs).
			Group("ura_anime_id").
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

func (r *repository) ListTagIDsByUraAnimeID(ctx context.Context, uraAnimeID int64) ([]int64, error) {
	var ids []int64

	query := r.db.WithContext(ctx).
		Table("ura_anime_tags").
		Where("ura_anime_id = ?", uraAnimeID)
	err := query.Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 返回所有【至少被一部 uraanime 关联】的 tag_id (去重)。
// 只扫 ura_anime_tags 关联表 (覆盖索引), 不碰主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("ura_anime_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedSeries 取 uraanime 在用系列 (去重排序)。
func (r *repository) ListUsedSeries(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&UraAnime{}).
		Where("series IS NOT NULL AND series <> ''").
		Distinct("series").
		Order("series").
		Pluck("series", &out).Error
	return out, err
}

// ListUsedMakers 取 uraanime 在用发行商 (去重排序)。
func (r *repository) ListUsedMakers(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&UraAnime{}).
		Where("maker IS NOT NULL AND maker <> ''").
		Distinct("maker").
		Order("maker").
		Pluck("maker", &out).Error
	return out, err
}

// ListUsedYears 取 uraanime 在用年份 (YEAR(release_date) 去重降序)。
func (r *repository) ListUsedYears(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&UraAnime{}).
		Where("release_date IS NOT NULL").
		Distinct("YEAR(release_date)").
		Order("YEAR(release_date) DESC").
		Pluck("YEAR(release_date)", &out).Error
	return out, err
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&UraAnime{}).
		Where("id = ?", id)

	return query.UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&UraAnime{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&UraAnime{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (跨方法复用的分页模板) ============

func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*UraAnime, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (同季度同日发布), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*UraAnime
	var total int64

	// 第 1 次 SQL: 总数 (复用 base 的 WHERE 条件)
	countErr := base.Session(&gorm.Session{}).Count(&total).Error
	if countErr != nil {
		return nil, 0, countErr
	}

	// 第 2 次 SQL: 当前页 (复用 base + Order/Offset/Limit)
	findErr := shared.OmitDetailOnly(base.Session(&gorm.Session{})).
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
		JoinTable: "ura_anime_tags", MediaTable: "ura_anime", MediaFK: "ura_anime_id",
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
	return shared.ListReleaseYearCounts(ctx, r.db, "ura_anime")
}

// ============ 组合筛选 ============

// filterSource 组合筛选的表与列 (没有评分列)。⛔ 全是常量 —— 会拼进 SQL。
var filterSource = shared.FilterSource{Table: "ura_anime", TagTable: "ura_anime_tags", TagFK: "ura_anime_id", Rating: false}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*UraAnime, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&UraAnime{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}

// ListFilterMatches 见接口注释。条件与排序都与 ListByFilter 同一处 (filterSource.Where / Order, 再加 listAndCount 的 id 兜底)。
func (r *repository) ListFilterMatches(ctx context.Context, f shared.Filter) ([]FilterMatch, error) {
	var out []FilterMatch
	err := filterSource.Where(r.db.WithContext(ctx).Table("ura_anime"), r.db, dimColumns, f).
		Select("id, COALESCE(series, '') AS raw").
		Order(filterSource.Order(f.Sort) + ", id DESC").
		Find(&out).Error
	return out, err
}

// seriesNewestRank 「最新一卷」的名次: 与维度统计挑最新一部同一个排序 (facetSource.OrderExpr = defaultOrder)。
var seriesNewestRank = "ROW_NUMBER() OVER (ORDER BY " + defaultOrder + ") AS newest"

// ListSeriesVolumes 见接口注释。一条 SQL 读几个短列 (全表几百行), 归组在 service 里做;
// 「最新一卷」的名次用窗口函数在同一条 SQL 里排出 (只数有系列名的卷, 名次只在同一系列里比较)。
func (r *repository) ListSeriesVolumes(ctx context.Context) ([]SeriesVolume, error) {
	var out []SeriesVolume
	err := r.db.WithContext(ctx).
		Table("ura_anime").
		Select("id, series AS raw, COALESCE(cover_url, '') AS cover, COALESCE(maker, '') AS mk, " +
			"COALESCE(YEAR(release_date), 0) AS y, release_date, " + seriesNewestRank).
		Where("series IS NOT NULL AND series <> ''").
		Order(seriesOrder).
		Find(&out).Error
	return out, err
}
