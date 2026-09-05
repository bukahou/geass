package repository

import (
	"context"
	"errors"
	"github.com/bukahou/geass-v3/pkg/binuuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/bukahou/geass-v3/internal/user/model"
)

// SettingRepository 封装 user_settings 表的数据访问。
// user_id 是 UNIQUE, 每用户一行 (一对一)。
type SettingRepository interface {
	// GetByUserID 找不到返 nil (service 层用 DefaultSetting 兜底)。
	GetByUserID(ctx context.Context, userID binuuid.ID) (*model.Setting, error)

	// Upsert 插入或更新 (一对一关系下 UPSERT 是最自然的 update settings 语义)。
	Upsert(ctx context.Context, s *model.Setting) error
}

type settingRepository struct {
	db *gorm.DB
}

func NewSettingRepository(db *gorm.DB) SettingRepository {
	return &settingRepository{db: db}
}

func (r *settingRepository) GetByUserID(ctx context.Context, userID binuuid.ID) (*model.Setting, error) {
	var s model.Setting
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Upsert 利用 MySQL `ON DUPLICATE KEY UPDATE` 一次完成 insert-or-update。
// 依赖 user_id 上的 UNIQUE 约束。
func (r *settingRepository) Upsert(ctx context.Context, s *model.Setting) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"language", "theme", "autoplay", "default_quality",
				"volume_level", "playback_speed", "show_subtitles",
				"subtitle_language", "notifications_enabled",
			}),
		}).
		Create(s).Error
}
