package tag

import (
	"context"

	"gorm.io/gorm"
)

// Repository 封装 tag 字典的数据访问。
//
// 设计约定:
//   - 全量返回 (无分页) — 数据量 ~99 条, 一次拉全
//   - 找不到记录返回空 slice, 不返 nil (前端遍历友好)
//   - 不暴露 create / update / delete (字典由运营在 Java admin 后台维护)
type Repository interface {

	// ListByIDs 批量取, 跨服务调用 (gateway 拼装) 用。
	// 输入 ids 为空时返回空 slice。
	ListByIDs(ctx context.Context, ids []int64) ([]*Tag, error)
}

type repository struct {
	db *gorm.DB
}

// NewRepository 工厂构造。db 由 register.go 注入。
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// ============ 查询 ============

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Tag, error) {
	if len(ids) == 0 {
		return []*Tag{}, nil
	}

	var items []*Tag

	query := r.db.WithContext(ctx).Where("id IN ?", ids)
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}
