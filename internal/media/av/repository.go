package av

import (
	"context"
	"errors"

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
	ListTagIDsByAVID(ctx context.Context, avID int64) ([]int64, error)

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

	items, total, err := r.listAndCount(base, offset, limit, "release_date DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByActress(ctx context.Context, actress string, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("actress LIKE ?", "%"+actress+"%")

	items, total, err := r.listAndCount(base, offset, limit, "release_date DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByMaker(ctx context.Context, maker string, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("maker LIKE ?", "%"+maker+"%")

	items, total, err := r.listAndCount(base, offset, limit, "release_date DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByYear(ctx context.Context, year string, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("YEAR(release_date) = ?", year)

	items, total, err := r.listAndCount(base, offset, limit, "release_date DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*AV, int64, error) {
	pattern := "%" + keyword + "%"

	base := r.db.WithContext(ctx).
		Model(&AV{}).
		Where("code LIKE ? OR title LIKE ? OR actress LIKE ?", pattern, pattern, pattern)

	items, total, err := r.listAndCount(base, offset, limit, "release_date DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*AV, int64, error) {
	base := r.db.WithContext(ctx).Model(&AV{})

	items, total, err := r.listAndCount(base, offset, limit, string(orderBy)+" DESC")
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

	items, total, err := r.listAndCount(base, offset, limit, "release_date DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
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
