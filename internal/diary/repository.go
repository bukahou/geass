package diary

import (
	"context"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// Repository 封装 diaries 表的数据访问。
//
// # ⛔⛔ 每一个方法都带 userID, 且都写进 WHERE
//
// 这不是冗余: 日记是私密内容, 而 id 是自增的 —— 只按 id 查/改/删的方法
// 一旦存在, 下一个人调用它时就会漏掉租户条件, 而漏掉的症状是
// "改到了别人的日记"且没有任何报错。⇒ 让"按 id 但不带 user"的方法【不存在】。
//
// 约定:
//   - 找不到返回 (nil, nil), 不算错误
//   - 软删除的行【一律不可见】(全部查询带 deleted_at IS NULL)
type Repository interface {
	// ListByUser 分页取我的日记 (最近在前)。
	// fromDate / toDate 为空串表示不限; 含两端。
	ListByUser(ctx context.Context, userID binuuid.ID, fromDate, toDate string, offset, limit int) ([]*Diary, int64, error)

	// GetByIDAndUser 取单条 —— ⚠️ 必须同时匹配 user_id。
	GetByIDAndUser(ctx context.Context, userID binuuid.ID, id int64) (*Diary, error)

	// Insert 新增。
	Insert(ctx context.Context, d *Diary) error

	// UpdateByIDAndUser 全量更新正文与可选字段, 返回受影响行数 (0 = 不存在或不属于我)。
	UpdateByIDAndUser(ctx context.Context, userID binuuid.ID, id int64, fields map[string]any) (int64, error)

	// SoftDeleteByIDAndUser 软删除, 返回受影响行数。
	SoftDeleteByIDAndUser(ctx context.Context, userID binuuid.ID, id int64) (int64, error)
}

type repository struct{ db *gorm.DB }

// NewDiaryRepository 构造 diaries 表的数据访问层。
func NewDiaryRepository(db *gorm.DB) Repository { return &repository{db: db} }

// alive 是所有查询的公共前缀: 只看未删除的行。
//
// ⛔ 不要在某个方法里"顺手"省掉它 —— 软删除的日记重新出现在列表里,
// 对用户就是"我删掉的东西又回来了"。
func (r *repository) alive(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Model(&Diary{}).Where("deleted_at IS NULL")
}

func (r *repository) ListByUser(ctx context.Context, userID binuuid.ID, fromDate, toDate string, offset, limit int) ([]*Diary, int64, error) {
	q := r.alive(ctx).Where("user_id = ?", userID)
	if fromDate != "" {
		q = q.Where("entry_date >= ?", fromDate)
	}
	if toDate != "" {
		q = q.Where("entry_date <= ?", toDate)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*Diary
	// ⚠️ 二级排序用 id: entry_date 同一天可能有多条, 只按日期排的话
	// 翻页时同日条目的相对顺序不稳定, 会出现重复或漏行。
	if err := q.Order("entry_date DESC, id DESC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) GetByIDAndUser(ctx context.Context, userID binuuid.ID, id int64) (*Diary, error) {
	var d Diary
	err := r.alive(ctx).Where("id = ? AND user_id = ?", id, userID).First(&d).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

func (r *repository) Insert(ctx context.Context, d *Diary) error {
	return r.db.WithContext(ctx).Create(d).Error
}

func (r *repository) UpdateByIDAndUser(ctx context.Context, userID binuuid.ID, id int64, fields map[string]any) (int64, error) {
	res := r.alive(ctx).Where("id = ? AND user_id = ?", id, userID).Updates(fields)
	return res.RowsAffected, res.Error
}

func (r *repository) SoftDeleteByIDAndUser(ctx context.Context, userID binuuid.ID, id int64) (int64, error) {
	res := r.alive(ctx).Where("id = ? AND user_id = ?", id, userID).
		Update("deleted_at", gorm.Expr("CURRENT_TIMESTAMP"))
	return res.RowsAffected, res.Error
}
