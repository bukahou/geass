package favorite

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/bukahou/geass/pkg/binuuid"
)

// RatingRepository 封装 ratings 表的数据访问。
type RatingRepository interface {
	// UpsertRating 写入或覆盖分数。changed=false 表示库里已经是这个分数 (行没有变化)。
	UpsertRating(ctx context.Context, r *Rating) (changed bool, err error)

	// DeleteRating 删掉评分, 返回受影响行数 (0 表示本来就没有)。
	DeleteRating(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (rowsAffected int64, err error)

	// SelectRatings 取 mediaIDs 中打过分的那些 (没打分的不返回)。
	SelectRatings(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*Rating, error)

	// ListRatingsByType 某类型里打过分的全部作品, 最多 limit 条 (顺序不定)。
	ListRatingsByType(ctx context.Context, userID binuuid.ID, mediaType string, limit int) ([]*Rating, error)
}

type ratingRepository struct {
	db *gorm.DB
}

// NewRatingRepository 构造 ratings 表的 repository。
func NewRatingRepository(db *gorm.DB) RatingRepository {
	return &ratingRepository{db: db}
}

// UpsertRating 一条 INSERT ... ON DUPLICATE KEY UPDATE stars = VALUES(stars), 并发的两次设置不会互相报主键冲突。
//
// 影响行数按 MySQL 协议: 新插入 1、改了分 2、已是同一分数 0 (go-sql-driver 默认不开 clientFoundRows)。
// DSN 若开了 clientFoundRows, 「已是同一分数」会报 1 而被当成改动 —— 只影响 unchanged 标记, 不影响库里的值。
func (r *ratingRepository) UpsertRating(ctx context.Context, rt *Rating) (bool, error) {
	res := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"stars"})}).
		Create(rt)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected != 0, nil
}

func (r *ratingRepository) DeleteRating(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Delete(&Rating{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func (r *ratingRepository) SelectRatings(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*Rating, error) {
	if len(mediaIDs) == 0 {
		return []*Rating{}, nil
	}
	var rows []*Rating
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id IN ?", userID, mediaType, mediaIDs).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListRatingsByType 走 idx_user_type_stars (user_id, media_type 是它的前缀)。
func (r *ratingRepository) ListRatingsByType(ctx context.Context, userID binuuid.ID, mediaType string, limit int) ([]*Rating, error) {
	var rows []*Rating
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ?", userID, mediaType).
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}
