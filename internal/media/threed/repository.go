package threed

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 threed 资源的数据访问。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*Threed, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Threed, error)

	ListAll(ctx context.Context, offset, limit int) ([]*Threed, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Threed, int64, error)
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Threed, int64, error)
	// ListByStudio / ListBySeries 精确匹配; 系列按卷号升序 (无卷号排最后)。
	// tagIDs 非空时再按标签 AND 筛。
	ListByStudio(ctx context.Context, studio string, tagIDs []int64, offset, limit int) ([]*Threed, int64, error)
	ListBySeries(ctx context.Context, series string, tagIDs []int64, offset, limit int) ([]*Threed, int64, error)

	// ListByTagIDs: AND 语义 — 同时含全部 tagIDs。
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Threed, int64, error)
	ListTagIDsByThreedID(ctx context.Context, threedID int64) ([]int64, error)
	// ListUsedTagIDs 取所有被【至少一部 threed 关联】过的 tag_id (去重)。题材筛选去死标签。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCountsWithPick 在用标签 + 作品数 (口径同 shared.ListUsedTagCounts), 每个标签再带最新发布 (同日 id 最大)那部的 id (配图用)。
	ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error)
	// ListFacetWorks / ListSummaryWorks / TagCountsOfIDs: 维度统计与维度页说明的素材 (见 av 同名方法)。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error)
	// ListByFilter 组合筛选 (条件见 filterSource, 维度匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Threed, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)
	ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error)
	TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error)
	// ListSummaryWorksByTags 题材维度的说明素材: 同时含全部 tagIDs 的作品 (条件与 ListByTagIDs 相同)。
	ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error)
	// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)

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

// 默认排序: created_at DESC, id DESC (threed 的 release_date 多为 NULL, 用入库时间更稳)。
// ⛔ 第二键 id DESC 不可省 (理由见 shared.StableOrder): 同一批导入的行入库时刻相同。
var defaultOrder = shared.StableOrder(string(OrderByCreatedAt))

// ============ 单条 / 批量 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*Threed, error) {
	var t Threed
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Threed, error) {
	if len(ids) == 0 {
		return []*Threed{}, nil
	}
	var items []*Threed
	err := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids)).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).Model(&Threed{})
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).Model(&Threed{})
	return r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Threed, int64, error) {
	p := shared.LikeContains(keyword)
	base := r.db.WithContext(ctx).
		Model(&Threed{}).
		Where("title LIKE ? OR studio LIKE ? OR series LIKE ?", p, p, p)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// ============ 维度筛选 (精确) ============

// dimColumns 各维度落在哪一列、怎么匹配 —— ListBy<维度>、维度统计、维度页说明共用这一份 (都是精确匹配)。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimStudio: {Column: "studio", Match: shared.MatchExact},
	shared.DimSeries: {Column: "series", Match: shared.MatchExact},
}

// facetSource 维度统计的取数列: 配图是封面, 新的 = 最新发布; 系列项的「工作室」取 studio。
var facetSource = shared.FacetSource{
	Table: "threed", CoverExpr: "cover_url", YearExpr: "YEAR(release_date)",
	VolumeExpr: "volume", MakerExpr: "studio", OrderExpr: defaultReleasedOrder,
	// 最近更新按入库日: 3D 的发行日不可靠 (网友作品大多没有)。
	LatestExpr: shared.CreatedAtSiteDateSQL,
}

// defaultReleasedOrder 最新发布在前 (发行日为空的沉底, 同日 id 大的在前)。
var defaultReleasedOrder = shared.StableOrder("release_date")

// summarySource 维度页说明的取数列: 「常在的工作室」取 studio; 3D 没有人名列。
var summarySource = shared.SummarySource{
	Table: "threed", IDColumn: "id", YearExpr: "YEAR(release_date)",
	MakerExpr: "studio", CastExpr: "''",
	TagTable: "threed_tags", TagFK: "threed_id",
}

// listByDim 维度筛选的分页模板: 维度条件 + 可选的标签 AND。
func (r *repository) listByDim(ctx context.Context, dim shared.FacetDim, value string, tagIDs []int64, order string, offset, limit int) ([]*Threed, int64, error) {
	base := dimColumns[dim].Where(r.db.WithContext(ctx).Model(&Threed{}), value)
	base = shared.WhereHasAllTags(base, r.db, "threed_tags", "threed_id", "id", tagIDs)
	return r.listAndCount(base, offset, limit, order)
}

func (r *repository) ListByStudio(ctx context.Context, studio string, tagIDs []int64, offset, limit int) ([]*Threed, int64, error) {
	return r.listByDim(ctx, shared.DimStudio, studio, tagIDs, defaultOrder, offset, limit)
}

// seriesOrder 卷号升序, 无卷号 (NULL) 排最后, 同卷号按入库时间, 再按 id。
// ⚠️ MySQL 的 NULL 在 ASC 里排最前, 所以先按 "volume IS NULL" 把它们推到后面。
// ⛔ 末尾的 id ASC 不可省: 无卷号的几部入库时刻可能相同, 没有它翻页会跳行。
const seriesOrder = "volume IS NULL, volume ASC, created_at ASC, id ASC"

func (r *repository) ListBySeries(ctx context.Context, series string, tagIDs []int64, offset, limit int) ([]*Threed, int64, error) {
	return r.listByDim(ctx, shared.DimSeries, series, tagIDs, seriesOrder, offset, limit)
}

// ============ Tag 关联筛选 (AND) ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Threed, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	// AND: 命中行 group 后 distinct tag 数 = 请求 tag 数, 即同时含全部。
	subQuery := r.db.Table("threed_tags").
		Select("threed_id").
		Where("tag_id IN ?", tagIDs).
		Group("threed_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&Threed{}).
		Where("id IN (?)", subQuery)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListTagIDsByThreedID(ctx context.Context, threedID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("threed_tags").
		Where("threed_id = ?", threedID).
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 只扫 threed_tags 关联表 (覆盖索引), 不碰主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("threed_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Threed{}).Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Threed{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Threed{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (分页模板, 复用 base 的 WHERE) ============

func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Threed, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (批量导入同一时刻入库), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Threed
	var total int64

	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	// ⭐ Omit 加在取列表的这一条上 (计数用不到列清单): 列表卡片不显示简介, 见 shared.DetailOnlyColumns
	if err := shared.OmitDetailOnly(base.Session(&gorm.Session{})).
		Order(order).Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListUsedTagCountsWithPick 见接口注释。挑的是最新发布 (同日 id 最大)那部。
func (r *repository) ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error) {
	return shared.ListUsedTagCountsWithPick(ctx, r.db, shared.TagPickSource{
		JoinTable: "threed_tags", MediaTable: "threed", MediaFK: "threed_id",
		OrderExpr: "m.release_date DESC, m.id DESC",
	}, limit)
}

// ListFacetWorks 维度统计的素材。不支持的维度返回 shared.ErrDimUnsupported。
func (r *repository) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListFacetWorks(ctx, r.db, facetSource, col)
}

// ListSummaryWorks 维度页说明的素材 (条件与 ListBy<维度> 相同)。
func (r *repository) ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListSummaryWorks(ctx, r.db, summarySource, col, value)
}

// TagCountsOfIDs 这些作品身上的标签 + 作品数。
func (r *repository) TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error) {
	return shared.TagCountsOfIDs(ctx, r.db, summarySource.TagTable, summarySource.TagFK, ids, exclude, limit)
}

// ListSummaryWorksByTags 见接口注释。
func (r *repository) ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error) {
	return shared.ListSummaryWorksByTags(ctx, r.db, summarySource, tagIDs)
}

// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。
func (r *repository) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return shared.ListReleaseYearCounts(ctx, r.db, "threed")
}

// ============ 组合筛选 ============

// filterSource 组合筛选的表与列 (没有评分列)。⛔ 全是常量 —— 会拼进 SQL。
var filterSource = shared.FilterSource{Table: "threed", TagTable: "threed_tags", TagFK: "threed_id", Rating: false}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Threed, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&Threed{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}
