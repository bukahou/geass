package repository

import (
	"context"
	"errors"
	"github.com/bukahou/geass/pkg/binuuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/bukahou/geass/internal/user/model"
)

// SettingRepository 封装 user_settings 表的数据访问。
// user_id 是 UNIQUE, 每用户一行 (一对一)。
type SettingRepository interface {
	// FindByUserID 第二个值 = 有没有存过; 没存过是正常情况 (service 层用 DefaultSetting 兜底), 不是错误。
	FindByUserID(ctx context.Context, userID binuuid.ID) (*model.Setting, bool, error)

	// Upsert 插入或更新 (一对一关系下 UPSERT 是最自然的 update settings 语义)。
	Upsert(ctx context.Context, s *model.Setting) error
}

type settingRepository struct {
	db *gorm.DB
}

func NewSettingRepository(db *gorm.DB) SettingRepository {
	return &settingRepository{db: db}
}

func (r *settingRepository) FindByUserID(ctx context.Context, userID binuuid.ID) (*model.Setting, bool, error) {
	var s model.Setting
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &s, true, nil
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
