package threed

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 threed 资源的数据访问。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*Threed, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Threed, error)

	ListAll(ctx context.Context, offset, limit int) ([]*Threed, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Threed, int64, error)
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Threed, int64, error)
	// ListByStudio / ListBySeries 精确匹配; 系列按卷号升序 (无卷号排最后)。
	ListByStudio(ctx context.Context, studio string, offset, limit int) ([]*Threed, int64, error)
	ListBySeries(ctx context.Context, series string, offset, limit int) ([]*Threed, int64, error)

	// ListByTagIDs: AND 语义 — 同时含全部 tagIDs。
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Threed, int64, error)
	ListTagIDsByThreedID(ctx context.Context, threedID int64) ([]int64, error)
	// ListUsedTagIDs 取所有被【至少一部 threed 关联】过的 tag_id (去重)。题材筛选去死标签。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数, 按 (count DESC, tag_id ASC)。
	// ⚠️ 第二排序键是稳定性用的 —— 否则同数标签的顺序会抖, 调用方"取前 N"跟着抖。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error)

	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// 默认排序: created_at DESC, id DESC (threed 的 release_date 多为 NULL, 用入库时间更稳)。
// ⛔ 第二键 id DESC 不可省 (理由见 shared.StableOrder): 同一批导入的行入库时刻相同。
var defaultOrder = shared.StableOrder(string(OrderByCreatedAt))

// ============ 单条 / 批量 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*Threed, error) {
	var t Threed
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Threed, error) {
	if len(ids) == 0 {
		return []*Threed{}, nil
	}
	var items []*Threed
	err := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids)).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).Model(&Threed{})
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).Model(&Threed{})
	return r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Threed{}).
		Where("title LIKE ?", shared.LikeContains(keyword))
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// ============ 维度筛选 (精确) ============

func (r *repository) ListByStudio(ctx context.Context, studio string, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).Model(&Threed{}).Where("studio = ?", studio)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// seriesOrder 卷号升序, 无卷号 (NULL) 排最后, 同卷号按入库时间, 再按 id。
// ⚠️ MySQL 的 NULL 在 ASC 里排最前, 所以先按 "volume IS NULL" 把它们推到后面。
// ⛔ 末尾的 id ASC 不可省: 无卷号的几部入库时刻可能相同, 没有它翻页会跳行。
const seriesOrder = "volume IS NULL, volume ASC, created_at ASC, id ASC"

func (r *repository) ListBySeries(ctx context.Context, series string, offset, limit int) ([]*Threed, int64, error) {
	base := r.db.WithContext(ctx).Model(&Threed{}).Where("series = ?", series)
	return r.listAndCount(base, offset, limit, seriesOrder)
}

// ============ Tag 关联筛选 (AND) ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Threed, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	// AND: 命中行 group 后 distinct tag 数 = 请求 tag 数, 即同时含全部。
	subQuery := r.db.Table("threed_tags").
		Select("threed_id").
		Where("tag_id IN ?", tagIDs).
		Group("threed_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&Threed{}).
		Where("id IN (?)", subQuery)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListTagIDsByThreedID(ctx context.Context, threedID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("threed_tags").
		Where("threed_id = ?", threedID).
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 只扫 threed_tags 关联表 (覆盖索引), 不碰主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("threed_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Threed{}).Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Threed{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Threed{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (分页模板, 复用 base 的 WHERE) ============

func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Threed, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (批量导入同一时刻入库), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Threed
	var total int64

	if err := shared.OmitDetailOnly(base.Session(&gorm.Session{})).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := base.Session(&gorm.Session{}).
		Order(order).Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListUsedTagCounts 见接口注释。
//
// ⛔ 表名是【常量】—— GORM 的 Table() 不转义表名, 接到外部输入上就是 SQL 注入。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error) {
	return shared.ListUsedTagCounts(ctx, r.db, "threed_tags", limit)
}
