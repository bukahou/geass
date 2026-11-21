package av

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 av 资源的数据访问。13 个方法 (跟 drama 13 个比, 删 2 个 ListByCountry/CountryAndTags, 加 GetByCode/ListByActress/ListByMaker)。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*AV, error)
	GetByCode(ctx context.Context, code string) (*AV, error) // av 独有, UNIQUE 索引查询
	ListByIDs(ctx context.Context, ids []int64) ([]*AV, error)

	ListAll(ctx context.Context, offset, limit int) ([]*AV, int64, error)
	ListByActress(ctx context.Context, actress string, offset, limit int) ([]*AV, int64, error)
	ListByMaker(ctx context.Context, maker string, offset, limit int) ([]*AV, int64, error)
	ListByYear(ctx context.Context, year string, offset, limit int) ([]*AV, int64, error)

	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*AV, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*AV, int64, error)

	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*AV, int64, error)
	// Query 全维度可组合筛选 (重构统一入口): 按非空字段动态叠加 AND 条件。
	Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*AV, int64, error)
	ListTagIDsByAVID(ctx context.Context, avID int64) ([]int64, error)

	// ListUsedTagIDs 取所有被【至少一部 av 关联】过的 tag_id (去重)。题材筛选器用。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数, 按 (count DESC, tag_id ASC)。
	// ⚠️ 第二排序键是稳定性用的 —— 否则同数标签的顺序会抖, 调用方"取前 N"跟着抖。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error)
	// ListActresses 取所有 av 的演员名 (去重)。演员筛选器用。
	ListActresses(ctx context.Context) ([]string, error)
	// ListActressRowCounts 按 actress 列【原串】分组计数 (合演行是一个原串)。
	// 拆分合演是 service 层的事, 这里只做聚合。
	ListActressRowCounts(ctx context.Context) ([]ActressRowCount, error)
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

func (r *repository) ListByActress(ctx context.Context, actress string, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("actress LIKE ?", shared.LikeContains(actress))

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByMaker(ctx context.Context, maker string, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("maker LIKE ?", shared.LikeContains(maker))

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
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
	pattern := shared.LikeContains(keyword)

	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("code LIKE ? OR title LIKE ? OR actress LIKE ?", pattern, pattern, pattern)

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
	Keyword string     // code/title/actress 多列模糊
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
		p := shared.LikeContains(f.Keyword)
		base = base.Where("code LIKE ? OR title LIKE ? OR actress LIKE ?", p, p, p)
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

// ActressRowCount 是 actress 列一个原串及其行数。
type ActressRowCount struct {
	Actress string
	Count   int
}

// ListActressRowCounts 按 actress 原串 GROUP BY 计数, 空值不计。
func (r *repository) ListActressRowCounts(ctx context.Context) ([]ActressRowCount, error) {
	var rows []ActressRowCount
	err := r.db.WithContext(ctx).
		Model(&AV{}).
		Select("actress, COUNT(*) AS count").
		Where("actress IS NOT NULL AND actress <> ''").
		Group("actress").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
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

// ListUsedTagCounts 见接口注释。
//
// ⛔ 表名是【常量】—— GORM 的 Table() 不转义表名, 接到外部输入上就是 SQL 注入。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error) {
	return shared.ListUsedTagCounts(ctx, r.db, "av_tags", limit)
}
