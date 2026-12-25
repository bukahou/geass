package history

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// Repository 封装 history 表的数据访问。
//
// 行的粒度是【一集一行】(user_id, media_type, media_id, episode); 单集资源 episode = 1。
// 作品级的视图 (列表、作品进度) 取该作品最近播放的那一集。
//
// 约定:
//   - 按条件取单行时, 没有就返回 gorm.ErrRecordNotFound
//   - 排序按 played_at DESC, id DESC (最近播放优先; 同一秒内后写入的优先)
type Repository interface {
	// ListLatestPerMedia 每部作品只取最近播放的那一集, 按 filter 过滤后分页; total 是过滤后的作品数。
	// after 给了就从那个位置的下一条起取, 不看 offset。
	ListLatestPerMedia(ctx context.Context, userID binuuid.ID, filter ListFilter, after *listposition.Row, offset, limit int) ([]*History, int64, error)

	// GetLatestByUserAndMedia 取某作品最近播放的那一集。
	GetLatestByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*History, error)

	// ListByUserAndMedia 取某作品的全部行 (各集), 按 latestFirst 排序; 没有记录返回空切片。
	ListByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) ([]*History, error)

	// ListByUserAndMedias 同一类型几部作品的全部行 (各集), 按 latestFirst 排序; ids 为空或都没有记录时返回空切片。
	ListByUserAndMedias(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*History, error)

	// GetByUserMediaEpisode 取某作品某一集。
	GetByUserMediaEpisode(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32) (*History, error)

	// InsertPlay 新增一集的记录 (开始播放, 没有进度)。这一集已经有记录时只刷新 played_at, 不动进度。
	InsertPlay(ctx context.Context, h *History) error

	// InsertProgress 新增一集的记录并带上进度。这一集已经有记录时用这次的进度覆盖并刷新 played_at。
	InsertProgress(ctx context.Context, h *History) error

	// UpdateProgressByID 按主键更新进度并刷新 played_at; 行不存在返回 gorm.ErrRecordNotFound。
	UpdateProgressByID(ctx context.Context, id int64, watchDuration, totalDuration int32, progressPercent float64, isCompleted bool) error

	// TouchPlayedAtByID 按主键只刷新 played_at (开始播放, 不动进度); 行不存在返回 gorm.ErrRecordNotFound。
	TouchPlayedAtByID(ctx context.Context, id int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// latestFirst 是全部查询共用的排序: 最近播放优先, 同一秒内按写入先后。
const latestFirst = "played_at DESC, id DESC"

// rankWithinMedia 给每部作品的行按 latestFirst 编号 (rn = 1 即该作品最近播放的那一集)。
const rankWithinMedia = "*, ROW_NUMBER() OVER (PARTITION BY media_type, media_id ORDER BY " + latestFirst + ") AS rn"

// ============ 查询 ============

func (r *repository) ListLatestPerMedia(ctx context.Context, userID binuuid.ID, filter ListFilter, after *listposition.Row, offset, limit int) ([]*History, int64, error) {
	scoped := func() *gorm.DB {
		q := r.db.WithContext(ctx).Model(&History{}).Where("user_id = ?", userID)
		if len(filter.MediaTypes) > 0 {
			q = q.Where("media_type IN ?", filter.MediaTypes)
		}
		return q
	}

	latest := func() *gorm.DB {
		q := r.db.WithContext(ctx).Table("(?) AS ranked", scoped().Select(rankWithinMedia)).Where("rn = 1")
		// 「没看完」判的是折叠后的那一行 (该作品最近播放的那一集), 所以条件放在外层
		if filter.UnfinishedOnly {
			q = q.Where("COALESCE(is_completed, 0) = 0")
		}
		return q
	}

	var total int64
	if err := latest().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if after != nil {
		offset = 0
	}
	var items []*History
	// 位置比的是折叠后的那一行, 所以也放在外层: 又播过的作品整部排到最前, 不会退回到更早的那一集
	err := after.RowsAfter(latest(), "played_at").Order(latestFirst).Offset(offset).Limit(limit).Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) GetLatestByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*History, error) {
	var h History
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Order(latestFirst).
		Take(&h).Error
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (r *repository) ListByUserAndMedia(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) ([]*History, error) {
	var rows []*History
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Order(latestFirst).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) ListByUserAndMedias(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*History, error) {
	if len(mediaIDs) == 0 {
		return nil, nil
	}
	var rows []*History
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id IN ?", userID, mediaType, mediaIDs).
		Order(latestFirst).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) GetByUserMediaEpisode(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32) (*History, error) {
	var h History
	// 库里还没有唯一键时, 同一集可能有并发写出的重复行, 取最近的那行保证结果确定
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ? AND episode = ?", userID, mediaType, mediaID, episode).
		Order(latestFirst).
		Take(&h).Error
	if err != nil {
		return nil, err
	}
	return &h, nil
}

// ============ 新增 / 更新 ============

// 两个新增都是一条「撞键就更新」的语句: 调用方查过没有这一集才来新增, 但查与写之间
// 另一个请求可能已经写了这一集。撞的是唯一键 uk_history_user_media_episode;
// 库里没有这个键时语句照常工作, 只是不会撞, 等同普通新增。
//
// 撞键时更新的列与按主键更新的两个方法 (TouchPlayedAtByID / UpdateProgressByID) 一致:
// 先到的请求走哪条路, 不影响这一集最后的样子。
var (
	playColumns     = []string{"played_at"}
	progressColumns = []string{"watch_duration", "total_duration", "progress_percent", "is_completed", "played_at"}
)

func (r *repository) InsertPlay(ctx context.Context, h *History) error {
	return r.insertOrUpdate(ctx, h, playColumns)
}

func (r *repository) InsertProgress(ctx context.Context, h *History) error {
	return r.insertOrUpdate(ctx, h, progressColumns)
}

func (r *repository) insertOrUpdate(ctx context.Context, h *History, updated []string) error {
	h.PlayedAt = time.Now()
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns(updated)}).
		Create(h).Error
}

func (r *repository) UpdateProgressByID(ctx context.Context, id int64,
	watchDuration, totalDuration int32, progressPercent float64, isCompleted bool) error {

	res := r.db.WithContext(ctx).
		Model(&History{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"watch_duration":   watchDuration,
			"total_duration":   totalDuration,
			"progress_percent": progressPercent,
			"is_completed":     isCompleted,
			"played_at":        time.Now(),
		})
	return r.requireRow(ctx, res, id)
}

func (r *repository) TouchPlayedAtByID(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).
		Model(&History{}).
		Where("id = ?", id).
		Update("played_at", time.Now())
	return r.requireRow(ctx, res, id)
}

// ============ 内部辅助 ============

// requireRow 判断按主键的 UPDATE 是否命中了行。
//
// MySQL / TiDB 的影响行数默认只数【值真的变了】的行: 同一秒内用相同的值再写一次
// (played_at 精度到秒) 会得到 0。所以 0 行时再查一次主键是否存在, 不存在才算没命中。
func (r *repository) requireRow(ctx context.Context, res *gorm.DB, id int64) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	var n int64
	if err := r.db.WithContext(ctx).Model(&History{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
