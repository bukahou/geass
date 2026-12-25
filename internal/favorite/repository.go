package favorite

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// Repository 封装 favorites 表的数据访问。
//
// 设计约定:
//   - Insert 重复时 GORM 返回 MySQL Duplicate Entry 错误, service 层判断
//   - 列表按 created_at DESC, id DESC (最近收藏优先; 同一秒内后写入的优先)
type Repository interface {
	// ListByUserID 取用户的一页收藏与总数。mediaTypes 为空 = 全部类型, 否则按类型集合筛选 (IN)。
	// after 给了就从那个位置的下一条起取, 不看 offset。
	ListByUserID(ctx context.Context, userID binuuid.ID, mediaTypes []string, after *listposition.Row, offset, limit int) ([]*Favorite, int64, error)

	// ExistsByUserAndMedia 某 user 是否收藏了某 media。
	ExistsByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (bool, error)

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

func (r *repository) ListByUserID(ctx context.Context, userID binuuid.ID, mediaTypes []string, after *listposition.Row, offset, limit int) ([]*Favorite, int64, error) {
	scoped := func() *gorm.DB {
		q := r.db.WithContext(ctx).Model(&Favorite{}).Where("user_id = ?", userID)
		if len(mediaTypes) > 0 {
			q = q.Where("media_type IN ?", mediaTypes)
		}
		return q
	}
	var total int64
	if err := scoped().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if after != nil {
		offset = 0
	}
	var items []*Favorite
	// ⚠️ 二级排序用 id: created_at 只到秒, 同一秒的几条只按它排时先后不定, 翻页会漏、会重。
	err := after.RowsAfter(scoped(), "created_at").Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ExistsByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (bool, error) {
	var f Favorite
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Take(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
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
