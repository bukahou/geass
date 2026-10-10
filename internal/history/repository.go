package history

import (
	"context"
	"errors"
	"github.com/bukahou/geass/pkg/binuuid"
	"time"

	"gorm.io/gorm"
)

// Repository 封装 history 表的数据访问。
//
// 设计约定:
//   - 找不到返回 (nil, nil), 不算错误
//   - dedup 在 service 层做 (先 SelectByUserAndMedia 再 Insert/Update)
//   - 排序按 played_at DESC (最近播放优先)
type Repository interface {
	// ListByUserID 取用户全部历史 (分页)。
	ListByUserID(ctx context.Context, userID binuuid.ID, offset, limit int) ([]*History, int64, error)

	// ListByUserIDAndTypes 按类型集合筛选 (IN) —— 单个类型就是只有一个元素的集合 (分页)。
	ListByUserIDAndTypes(ctx context.Context, userID binuuid.ID, mediaTypes []string, offset, limit int) ([]*History, int64, error)

	// GetByUserAndMedia 取某 media 的最新一条 (按 played_at DESC LIMIT 1)。
	GetByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*History, error)

	// GetByUserAndAnimeEpisode 取 anime 某集独立进度。
	GetByUserAndAnimeEpisode(ctx context.Context, userID binuuid.ID, animeID int64, episode int32) (*History, error)

	// Insert 新增历史记录, 返回插入的 ID。
	Insert(ctx context.Context, h *History) error

	// UpdateProgress 更新进度字段 (watch_duration / total_duration / progress_percent / is_completed / played_at)。
	UpdateProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32,
		watchDuration, totalDuration int32, progressPercent float64, isCompleted bool) error

	// UpdatePlayedAt 仅更新 played_at (RecordPlay 已存在场景, 不动进度)。
	UpdatePlayedAt(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) error

	// 注: Delete / DeleteByUserID 暂不开放, 后续视需求恢复
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// ============ 查询 ============

func (r *repository) ListByUserID(ctx context.Context, userID binuuid.ID, offset, limit int) ([]*History, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&History{}).
		Where("user_id = ?", userID)

	items, total, err := r.listAndCount(base, offset, limit, "played_at DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByUserIDAndTypes(ctx context.Context, userID binuuid.ID, mediaTypes []string, offset, limit int) ([]*History, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&History{}).
		Where("user_id = ? AND media_type IN ?", userID, mediaTypes)

	items, total, err := r.listAndCount(base, offset, limit, "played_at DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) GetByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*History, error) {
	var h History

	query := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Order("played_at DESC")
	err := query.Take(&h).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (r *repository) GetByUserAndAnimeEpisode(ctx context.Context, userID binuuid.ID, animeID int64, episode int32) (*History, error) {
	var h History

	query := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = 'anime' AND media_id = ? AND episode = ?", userID, animeID, episode)
	err := query.Take(&h).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

// ============ 新增 / 更新 ============

func (r *repository) Insert(ctx context.Context, h *History) error {
	if h.PlayedAt.IsZero() {
		h.PlayedAt = time.Now()
	}
	return r.db.WithContext(ctx).Create(h).Error
}

func (r *repository) UpdateProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32,
	watchDuration, totalDuration int32, progressPercent float64, isCompleted bool) error {

	query := r.db.WithContext(ctx).
		Model(&History{}).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID)

	// anime 按集独立, episode 大于 0 时增加 WHERE 条件
	if episode > 0 {
		query = query.Where("episode = ?", episode)
	}

	return query.Updates(map[string]any{
		"watch_duration":   watchDuration,
		"total_duration":   totalDuration,
		"progress_percent": progressPercent,
		"is_completed":     isCompleted,
		"played_at":        time.Now(),
	}).Error
}

func (r *repository) UpdatePlayedAt(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) error {
	query := r.db.WithContext(ctx).
		Model(&History{}).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID)

	return query.Update("played_at", time.Now()).Error
}

// ============ 内部辅助 ============

// listAndCount 分页 + 总数的通用模板, 跟 media/anime 风格一致。
func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*History, int64, error) {
	var items []*History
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
