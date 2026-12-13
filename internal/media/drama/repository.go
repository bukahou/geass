package drama

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 drama 资源的所有数据访问 (主表 + 关联表)。
//
// 跟 anime.Repository 的差异:
//   - 删除 ListByStudio / ListBySeason (drama 表无对应字段)
//   - 新增 ListByCountry (drama 独有 country 字段)
//   - ListByYear 用 release_date 年份, 不是 anime 的 season 前缀匹配
//   - SearchByKeyword 跨 title_cn / title_original 两列 (anime 是三列)
//
// 设计约定 (跟 anime 一致):
//   - 找不到记录返回 (nil, nil), 不算错误
//   - 列表方法返回 (items, total, err), 一次查询拿到分页 + 总数
//   - Tag 关联只返回 ID 列表
type Repository interface {
	// 单条
	GetByID(ctx context.Context, id int64) (*Drama, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Drama, error)

	// 分页列表
	ListAll(ctx context.Context, offset, limit int) ([]*Drama, int64, error)
	ListByType(ctx context.Context, dramaType string, offset, limit int) ([]*Drama, int64, error)
	ListByCountry(ctx context.Context, country string, offset, limit int) ([]*Drama, int64, error)
	ListByYear(ctx context.Context, year string, offset, limit int) ([]*Drama, int64, error)

	// 搜索 & 排序
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Drama, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Drama, int64, error)

	// 标签筛选 (AND 语义, 跟 anime 子查询模式一致)
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Drama, int64, error)
	// Query 全维度可组合筛选 (重构统一入口): 按非空字段动态叠加 AND 条件。
	Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*Drama, int64, error)

	// 子表 (2026-08-23 起启用 drama_episodes, 此前集数靠 total_episodes 硬生成)
	ListEpisodesByDramaID(ctx context.Context, dramaID int64) ([]*Episode, error)

	// Tag 关联
	ListTagIDsByDramaID(ctx context.Context, dramaID int64) ([]int64, error)

	// ListUsedTagIDs 取所有被【至少一部 drama 关联】过的 tag_id (去重)。题材筛选器用。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数, 按 (count DESC, tag_id ASC)。
	// ⚠️ 第二排序键是稳定性用的 —— 否则同数标签的顺序会抖, 调用方"取前 N"跟着抖。
	// 每个标签带配图 (评分最高那部的横版剧照相对路径, 没有时取封面)。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)
	// ListReleaseYearCounts 各首播年份 (release_date) 的作品数, 年份升序。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)
	// ListUsedCountries 取所有【至少有一部 drama】的 country code (去重)。地区筛选器用。
	ListUsedCountries(ctx context.Context) ([]string, error)
	// ListFacetWorks 维度统计的素材: 这一维度有值的全部作品的窄行, 评分最高在前 (配图取最前且有图的那部)。
	// 每个取值的作品数 = 拿它去 ListByCountry 查到的总数 (两边共用 dimColumns 的匹配规则)。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error)
	// ListByFilter 组合筛选 (条件见 filterSource, 维度匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Drama, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)
	ListUsedYears(ctx context.Context) ([]string, error)

	// 统计变更 (原子自增/自减)
	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type repository struct {
	db *gorm.DB
}

// NewRepository 工厂构造, db 由 cmd/media/main.go 注入。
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

func (r *repository) GetByID(ctx context.Context, id int64) (*Drama, error) {
	var d Drama

	query := r.db.WithContext(ctx).Where("id = ?", id)
	err := query.Take(&d).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Drama, error) {
	if len(ids) == 0 {
		return []*Drama{}, nil
	}

	var items []*Drama

	query := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids))
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
	base := r.db.WithContext(ctx).Model(&Drama{})

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByType(ctx context.Context, dramaType string, offset, limit int) ([]*Drama, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Drama{}).
		Where("drama_type = ?", dramaType)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// dimColumns 各维度落在哪一列、怎么匹配 —— ListByCountry、Query 的地区条件、维度统计共用这一份。
// country 是单值的 ISO 3166 码, 整串相等。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimCountry: {Column: "country", Match: shared.MatchExact},
}

// facetSource 维度统计的取数列: 配图是横版剧照 (没有时取封面), 挑评分最高 (同分 id 最大) 且有图的那部;
// 年份跨度不给 (契约里只有私密类型给)。
var facetSource = shared.FacetSource{
	Table: "drama", CoverExpr: "COALESCE(NULLIF(backdrop_url, ''), cover_url)", YearExpr: "0",
	VolumeExpr: "0", MakerExpr: "''", OrderExpr: "rating DESC, id DESC",
	// 最近更新按首播日 (来自 TMDb, 靠得住)。
	LatestExpr: "release_date",
}

// ListFacetWorks 见接口注释。不支持的维度返回 shared.ErrDimUnsupported。
func (r *repository) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListFacetWorks(ctx, r.db, facetSource, col)
}

func (r *repository) ListByCountry(ctx context.Context, country string, offset, limit int) ([]*Drama, int64, error) {
	base := dimColumns[shared.DimCountry].Where(r.db.WithContext(ctx).Model(&Drama{}), country)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListByYear 用 YEAR(release_date) 函数, 跟 anime 的 season LIKE 模式不同。
func (r *repository) ListByYear(ctx context.Context, year string, offset, limit int) ([]*Drama, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Drama{}).
		Where("YEAR(release_date) = ?", year)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Drama, int64, error) {
	pattern := shared.LikeContains(keyword)

	base := r.db.WithContext(ctx).
		Model(&Drama{}).
		Where("title_cn LIKE ? OR title_original LIKE ?", pattern, pattern)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Drama, int64, error) {
	base := r.db.WithContext(ctx).Model(&Drama{})

	items, total, err := r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ============ Tag 关联筛选 ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Drama, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	// 子查询: 找出"同时拥有所有指定 tag" 的 drama_id (AND 语义靠 HAVING COUNT = N 实现)。
	subQuery := r.db.Table("drama_tags").
		Select("drama_id").
		Where("tag_id IN ?", tagIDs).
		Group("drama_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&Drama{}).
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
	Type    string     // drama_type 精确
	Country string     // country 精确
	Year    string     // YEAR(release_date) 精确
	Keyword string     // title_cn/title_original 模糊
	OrderBy OrderField // 排序 (空=release_date)
}

// Query 按 QueryFilter 非空字段动态拼 WHERE (AND 组合)。
func (r *repository) Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*Drama, int64, error) {
	base := r.db.WithContext(ctx).Model(&Drama{})

	if f.Type != "" {
		base = base.Where("drama_type = ?", f.Type)
	}
	if f.Country != "" {
		base = dimColumns[shared.DimCountry].Where(base, f.Country)
	}
	if f.Year != "" {
		base = base.Where("YEAR(release_date) = ?", f.Year)
	}
	if f.Keyword != "" {
		p := shared.LikeContains(f.Keyword)
		base = base.Where("title_cn LIKE ? OR title_original LIKE ?", p, p)
	}
	if len(f.TagIDs) > 0 {
		subQuery := r.db.Table("drama_tags").
			Select("drama_id").
			Where("tag_id IN ?", f.TagIDs).
			Group("drama_id").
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

// ListEpisodesByDramaID 取一部剧的全部集, 按集号升序 (跟 anime 同模式)。
// 没有集记录时返回空切片, 由 service 决定如何降级。
func (r *repository) ListEpisodesByDramaID(ctx context.Context, dramaID int64) ([]*Episode, error) {
	var items []*Episode

	err := r.db.WithContext(ctx).
		Where("drama_id = ?", dramaID).
		Order("episode_num ASC").
		Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *repository) ListTagIDsByDramaID(ctx context.Context, dramaID int64) ([]int64, error) {
	var ids []int64

	query := r.db.WithContext(ctx).
		Table("drama_tags").
		Where("drama_id = ?", dramaID)
	err := query.Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 返回所有【至少被一部 drama 关联】的 tag_id (去重)。
// 只扫 drama_tags 关联表 (覆盖索引), 不碰 drama 主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("drama_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedCountries 返回所有【至少有一部 drama】的 country code (去重)。
// 走 drama 主表 country 列 (idx_country 松散索引扫描), 替代前端硬编码国家列表。
func (r *repository) ListUsedCountries(ctx context.Context) ([]string, error) {
	var countries []string
	err := r.db.WithContext(ctx).
		Model(&Drama{}).
		Distinct("country").
		Pluck("country", &countries).Error
	if err != nil {
		return nil, err
	}
	return countries, nil
}

// ListUsedYears 取 drama 在用年份 (YEAR(release_date) 去重降序)。
func (r *repository) ListUsedYears(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&Drama{}).
		Where("release_date IS NOT NULL").
		Distinct("YEAR(release_date)").
		Order("YEAR(release_date) DESC").
		Pluck("YEAR(release_date)", &out).Error
	return out, err
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Drama{}).
		Where("id = ?", id)

	return query.UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Drama{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	// GREATEST(... - 1, 0) 防止已经为 0 时减到负数。
	query := r.db.WithContext(ctx).
		Model(&Drama{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (跨方法复用的分页模板) ============

// listAndCount 是分页列表 + 总数的通用模板。
//
// Session({}) 让 base 在 Count 后不被污染, 之后还能调用 Find。
func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Drama, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时, 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Drama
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

// tagImageSource 标签配图的取法: 横版剧照优先, 没有 (NULL 或空串) 时取封面。
//
// ⛔ 全是常量 —— 这几个名字会拼进 SQL。
var tagImageSource = shared.TagImageSource{
	JoinTable: "drama_tags", MediaTable: "drama", MediaFK: "drama_id",
	ImageExpr: "COALESCE(NULLIF(m.backdrop_url, ''), m.cover_url)",
}

// ListUsedTagCounts 见接口注释。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	return shared.ListUsedTagCountsWithImage(ctx, r.db, tagImageSource, limit)
}

// ListReleaseYearCounts 见接口注释。⛔ 表名是常量。
func (r *repository) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return shared.ListReleaseYearCounts(ctx, r.db, "drama")
}

// ============ 组合筛选 ============

// filterSource 组合筛选的表与列 (有评分列, 可按评分排; 有完结状态列)。⛔ 全是常量 —— 会拼进 SQL。
var filterSource = shared.FilterSource{Table: "drama", TagTable: "drama_tags", TagFK: "drama_id", Rating: true, Completion: true}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Drama, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&Drama{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}
