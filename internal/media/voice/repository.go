package voice

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
)

// Repository 封装 voice 资源的数据访问。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*Voice, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Voice, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Voice, int64, error)
	ListBySeries(ctx context.Context, series string, offset, limit int) ([]*Voice, int64, error)
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Voice, int64, error)
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Voice, int64, error)
	ListTagIDsByVoiceID(ctx context.Context, voiceID int64) ([]int64, error)
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error)
}

// omitColumns 任何查询都不读的列。
//
// ⭐ 与其余资源的 shared.OmitDetailOnly【刻意不同】:
//   - 那边剔的是 description (列表不显示简介), 而 voice 的列表【就要简介全文】
//   - 这边剔的是 audio_fingerprint —— 单行约 115KB, 只给查重用, 对外永远不需要
//
// ⛔ 不要换成 OmitDetailOnly, 那会让列表上的简介全部消失。
var omitColumns = []string{"audio_fingerprint"}

// orderLatest 默认排序: 最新入库在前。
var orderLatest = shared.StableOrder(string(OrderByCreatedAt))

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// selectVoice 所有读 voice 主表的查询都从这里起步, 保证 omitColumns 不被漏掉。
func (r *repository) selectVoice(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Model(&Voice{}).Omit(omitColumns...)
}

func (r *repository) GetByID(ctx context.Context, id int64) (*Voice, error) {
	var v Voice
	err := r.selectVoice(ctx).Where("id = ?", id).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Voice, error) {
	if len(ids) == 0 {
		return []*Voice{}, nil
	}
	var items []*Voice
	if err := r.selectVoice(ctx).Where("id IN ?", ids).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Voice, int64, error) {
	return r.listAndCount(r.selectVoice(ctx), offset, limit, shared.StableOrder(string(orderBy)))
}

// ListBySeries 精确匹配 series, 按集号升序 —— 系列内是有先后的, ⛔ 不按入库时间。
//
// ⚠️ 精确而非 LIKE: 系列名是从文件名解析出来的完整串, 子串匹配会把
// 「女友的露出和调教」与「女友的露出和调教 第七部」混成一个系列。
func (r *repository) ListBySeries(ctx context.Context, series string, offset, limit int) ([]*Voice, int64, error) {
	base := r.selectVoice(ctx).Where("series = ?", series)
	return r.listAndCount(base, offset, limit, "episode_no ASC, id ASC")
}

// SearchByKeyword title / author / description 三列 LIKE。
func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Voice, int64, error) {
	p := "%" + keyword + "%"
	base := r.selectVoice(ctx).Where("title LIKE ? OR author LIKE ? OR description LIKE ?", p, p, p)
	return r.listAndCount(base, offset, limit, orderLatest)
}

// ListByTagIDs AND 语义: 同时含全部 tag。空列表 = 全部 (与其余资源一致)。
func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Voice, int64, error) {
	base := r.selectVoice(ctx)
	if len(tagIDs) > 0 {
		sub := r.db.Table("voice_tags").
			Select("voice_id").
			Where("tag_id IN ?", tagIDs).
			Group("voice_id").
			Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))
		base = base.Where("id IN (?)", sub)
	}
	return r.listAndCount(base, offset, limit, orderLatest)
}

func (r *repository) ListTagIDsByVoiceID(ctx context.Context, voiceID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Table("voice_tags").
		Where("voice_id = ?", voiceID).
		Order("tag_id").
		Pluck("tag_id", &ids).Error
	return ids, err
}

// ListUsedTagCounts ⛔ 表名是常量 —— GORM 的 Table() 不转义表名。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error) {
	return shared.ListUsedTagCounts(ctx, r.db, "voice_tags", limit)
}

// listAndCount 分页模板。order 必须来自本包常量 (拼进 SQL, 不转义)。
func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Voice, int64, error) {
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*Voice
	err := base.Session(&gorm.Session{}).
		Order(order).
		Offset(offset).
		Limit(limit).
		Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
