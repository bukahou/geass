package repository

import (
	"context"
	"errors"
	"github.com/bukahou/geass/pkg/binuuid"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
)

// StatsRepository 封装 user_stats 表的数据访问 (只读)。
//
// 注: 实际写入由 history / favorite 服务在播放/收藏时反向更新
// (跨服务异步, v1 暂未实现, 当前 DB 数据由 Java 旧版定型)。
type StatsRepository interface {
	// FindByUserID 第二个值 = 有没有这一行; 没有是正常情况 (service 层用 DefaultStats 兜底返零值), 不是错误。
	FindByUserID(ctx context.Context, userID binuuid.ID) (*model.Stats, bool, error)
}

type statsRepository struct {
	db *gorm.DB
}

func NewStatsRepository(db *gorm.DB) StatsRepository {
	return &statsRepository{db: db}
}

func (r *statsRepository) FindByUserID(ctx context.Context, userID binuuid.ID) (*model.Stats, bool, error) {
	var s model.Stats
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &s, true, nil
}
