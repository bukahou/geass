package favorite

import (
	"context"
	"errors"
	"github.com/bukahou/geass/pkg/binuuid"

	"gorm.io/gorm"
)

// Repository 封装 favorites 表的数据访问。
//
// 设计约定:
//   - 找不到返回 (nil, nil), 不算错误
//   - Insert 重复时 GORM 返回 MySQL Duplicate Entry 错误, service 层判断
//   - 列表按 created_at DESC (最近收藏优先)
type Repository interface {
	// ListByUserID 取用户全部收藏 (分页)
	ListByUserID(ctx context.Context, userID binuuid.ID, offset, limit int) ([]*Favorite, int64, error)

	// ListByUserIDAndTypes 按类型集合筛选 (IN) —— 单个类型就是只有一个元素的集合
	ListByUserIDAndTypes(ctx context.Context, userID binuuid.ID, mediaTypes []string, offset, limit int) ([]*Favorite, int64, error)

	// GetByUserAndMedia 检查某 user 是否收藏某 media (找不到返回 nil)
	GetByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*Favorite, error)

	// SelectByUserAndMediaIDs 批量取已收藏的 media_id 子集 (BatchCheck 用)
	SelectByUserAndMediaIDs(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*Favorite, error)

	// Insert 新增 (DB UNIQUE 兜底重复)
	Insert(ctx context.Context, f *Favorite) error

	// Delete 移除收藏, 返回受影响行数 (0 表示不存在)
	Delete(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (rowsAffected int64, err error)

	// ListMediaIDsByType 某类型里收藏了的全部 media_id, 最多 limit 个 (顺序不定)
	ListMediaIDsByType(ctx context.Context, userID binuuid.ID, mediaType string, limit int) ([]int64, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// ============ 查询 ============

func (r *repository) ListByUserID(ctx context.Context, userID binuuid.ID, offset, limit int) ([]*Favorite, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Favorite{}).
		Where("user_id = ?", userID)

	items, total, err := r.listAndCount(base, offset, limit, "created_at DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByUserIDAndTypes(ctx context.Context, userID binuuid.ID, mediaTypes []string, offset, limit int) ([]*Favorite, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Favorite{}).
		Where("user_id = ? AND media_type IN ?", userID, mediaTypes)

	items, total, err := r.listAndCount(base, offset, limit, "created_at DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) GetByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*Favorite, error) {
	var f Favorite

	query := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID)
	err := query.Take(&f).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *repository) SelectByUserAndMediaIDs(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*Favorite, error) {
	if len(mediaIDs) == 0 {
		return []*Favorite{}, nil
	}

	var items []*Favorite

	query := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id IN ?", userID, mediaType, mediaIDs)
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 新增 / 删除 ============

func (r *repository) Insert(ctx context.Context, f *Favorite) error {
	return r.db.WithContext(ctx).Create(f).Error
}

func (r *repository) Delete(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (int64, error) {
	query := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Delete(&Favorite{})

	if query.Error != nil {
		return 0, query.Error
	}
	return query.RowsAffected, nil
}

// ============ 内部辅助 ============

func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Favorite, int64, error) {
	var items []*Favorite
	var total int64

	countErr := base.Session(&gorm.Session{}).Count(&total).Error
	if countErr != nil {
		return nil, 0, countErr
	}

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

func (r *repository) ListMediaIDsByType(ctx context.Context, userID binuuid.ID, mediaType string, limit int) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Model(&Favorite{}).
		Where("user_id = ? AND media_type = ?", userID, mediaType).
		Limit(limit).
		Pluck("media_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}
