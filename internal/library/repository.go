package library

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// Repository 封装 follows / collections / collection_items 三张表。
//
// ⛔⛔ 每个方法都带 userID 且写进 WHERE —— 与 diary 同一条纪律:
// "按 id 但不带 user"的方法【不存在】, 于是"改到别人片单"这件事没有可调用的入口。
// ⚠️ 片单的 id 是自增的, 所以这条尤其重要。
type Repository interface {
	// ---- follows ----
	InsertFollow(ctx context.Context, f *Follow) error
	DeleteFollow(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (int64, error)
	// ListFollows mediaTypes 为空 = 全部类型; 否则 IN 过滤 (数据库里过滤, 分页准确)
	ListFollows(ctx context.Context, userID binuuid.ID, mediaTypes []string, offset, limit int) ([]*Follow, int64, error)
	// SelectFollowedIDs 批量查"这一批里我追了哪些"
	SelectFollowedIDs(ctx context.Context, userID binuuid.ID, mediaType string, ids []int64) ([]int64, error)
	// AllFollows 取全部 (给"更新了"用; 一个人追的番是几十量级, 不分页)
	AllFollows(ctx context.Context, userID binuuid.ID) ([]*Follow, error)

	// ---- collections ----
	ListCollections(ctx context.Context, userID binuuid.ID) ([]*Collection, error)
	// GetCollection 取这个用户的一个片单; 没有 (或不属于他) 返回 gorm.ErrRecordNotFound。
	GetCollection(ctx context.Context, userID binuuid.ID, id int64) (*Collection, error)
	InsertCollection(ctx context.Context, c *Collection) error
	UpdateCollection(ctx context.Context, userID binuuid.ID, id int64, fields map[string]any) (int64, error)
	DeleteCollection(ctx context.Context, userID binuuid.ID, id int64) (int64, error)

	// ---- collection_items ----
	// ListItems 一页成员与总数。after 给了就从那个位置的下一部起取, 不看 offset。
	ListItems(ctx context.Context, collectionID int64, types []string, after *ItemPosition, offset, limit int) ([]*CollectionItem, int64, error)
	// PreviewItems 每个片单取前几条, 供列表页画封面堆
	PreviewItems(ctx context.Context, collectionIDs []int64, perCollection int, types []string) (map[int64][]*CollectionItem, error)
	CountItems(ctx context.Context, collectionIDs []int64, types []string) (map[int64]int, error)
	// CollectionsContaining 这些片单里哪些收了 (mediaType, mediaID); 结果只含收了的片单 id。
	// ⚠️ collectionIDs 必须是调用者自己的片单 (由 ListCollections 按 user_id 取出) —— 本方法不再核对归属。
	CollectionsContaining(ctx context.Context, collectionIDs []int64, mediaType string, mediaID int64) (map[int64]bool, error)
	InsertItem(ctx context.Context, it *CollectionItem) error
	DeleteItem(ctx context.Context, collectionID int64, mediaType string, mediaID int64) (int64, error)
}

type repository struct{ db *gorm.DB }

// NewLibraryRepository 构造数据访问层。
func NewLibraryRepository(db *gorm.DB) Repository { return &repository{db: db} }

// ---- follows ----

func (r *repository) InsertFollow(ctx context.Context, f *Follow) error {
	// ⭐ 幂等: 主键冲突时忽略 —— "追"的期望结果是"追上了", 重复请求结果相同。
	// ⛔ 不用 FirstOrCreate: 那是"先查再写", 并发下仍会撞主键。
	return r.db.WithContext(ctx).
		Exec(`INSERT IGNORE INTO follows (user_id, media_type, media_id, since) VALUES (?, ?, ?, NOW())`,
			f.UserID, f.MediaType, f.MediaID).Error
}

func (r *repository) DeleteFollow(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Delete(&Follow{})
	return res.RowsAffected, res.Error
}

func (r *repository) ListFollows(ctx context.Context, userID binuuid.ID, mediaTypes []string, offset, limit int) ([]*Follow, int64, error) {
	q := r.db.WithContext(ctx).Model(&Follow{}).Where("user_id = ?", userID)
	if len(mediaTypes) > 0 {
		q = q.Where("media_type IN ?", mediaTypes)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*Follow
	// ⚠️ 二级排序用 (media_type, media_id): since 可能同秒, 只按它排会让翻页跳行。
	if err := q.Order("since DESC, media_type, media_id").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SelectFollowedIDs(ctx context.Context, userID binuuid.ID, mediaType string, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []int64
	err := r.db.WithContext(ctx).Model(&Follow{}).
		Where("user_id = ? AND media_type = ? AND media_id IN ?", userID, mediaType, ids).
		Pluck("media_id", &out).Error
	return out, err
}

func (r *repository) AllFollows(ctx context.Context, userID binuuid.ID) ([]*Follow, error) {
	var items []*Follow
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Find(&items).Error
	return items, err
}

// ---- collections ----

func (r *repository) ListCollections(ctx context.Context, userID binuuid.ID) ([]*Collection, error) {
	var items []*Collection
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("updated_at DESC, id DESC").Find(&items).Error
	return items, err
}

func (r *repository) GetCollection(ctx context.Context, userID binuuid.ID, id int64) (*Collection, error) {
	var c Collection
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&c).Error
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repository) InsertCollection(ctx context.Context, c *Collection) error {
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *repository) UpdateCollection(ctx context.Context, userID binuuid.ID, id int64, fields map[string]any) (int64, error) {
	res := r.db.WithContext(ctx).Model(&Collection{}).
		Where("id = ? AND user_id = ?", id, userID).Updates(fields)
	return res.RowsAffected, res.Error
}

func (r *repository) DeleteCollection(ctx context.Context, userID binuuid.ID, id int64) (int64, error) {
	// ⚠️ 先删成员再删片单 —— 反过来的话中途失败会留下一批指向不存在片单的孤儿行。
	// ⛔ 表间没有外键 (TiDB 上外键代价高), 所以这个顺序是唯一的保证。
	var affected int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var c Collection
		if err := tx.Where("id = ? AND user_id = ?", id, userID).First(&c).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil // affected 保持 0
			}
			return err
		}
		if err := tx.Where("collection_id = ?", id).Delete(&CollectionItem{}).Error; err != nil {
			return err
		}
		res := tx.Where("id = ? AND user_id = ?", id, userID).Delete(&Collection{})
		affected = res.RowsAffected
		return res.Error
	})
	return affected, err
}

// ---- collection_items ----

func (r *repository) ListItems(ctx context.Context, collectionID int64, types []string, after *ItemPosition, offset, limit int) ([]*CollectionItem, int64, error) {
	q := r.db.WithContext(ctx).Model(&CollectionItem{}).Where("collection_id = ?", collectionID)
	if len(types) > 0 {
		q = q.Where("media_type IN ?", types)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if after != nil {
		// ⚠️ 与下面的 ORDER BY 是同一个排序键, 改一处必须两处一起改 (Test落库_片单按上一部翻页 会抓到)
		q = q.Where("added_at <= ? AND (added_at < ? OR media_type > ? OR (media_type = ? AND media_id > ?))",
			after.AddedAt, after.AddedAt, after.MediaType, after.MediaType, after.MediaID)
		offset = 0
	}
	var items []*CollectionItem
	if err := q.Order("added_at DESC, media_type, media_id").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) PreviewItems(ctx context.Context, ids []int64, per int, types []string) (map[int64][]*CollectionItem, error) {
	out := map[int64][]*CollectionItem{}
	if len(ids) == 0 {
		return out, nil
	}
	// ⚠️ 每个片单单独查 N 条, 而不是一条 SQL 取全部再在内存里分组 ——
	// 后者在片单很大时会把整张表拉进内存。片单数量是个位数, N+1 在这里是划算的。
	for _, id := range ids {
		var items []*CollectionItem
		q := r.db.WithContext(ctx).Where("collection_id = ?", id)
		if len(types) > 0 {
			q = q.Where("media_type IN ?", types)
		}
		if err := q.Order("added_at DESC").Limit(per).Find(&items).Error; err != nil {
			return nil, err
		}
		out[id] = items
	}
	return out, nil
}

func (r *repository) CountItems(ctx context.Context, ids []int64, types []string) (map[int64]int, error) {
	out := map[int64]int{}
	if len(ids) == 0 {
		return out, nil
	}
	type row struct {
		CollectionID int64
		N            int
	}
	var rows []row
	q := r.db.WithContext(ctx).Model(&CollectionItem{}).
		Select("collection_id, COUNT(*) AS n").
		Where("collection_id IN ?", ids)
	if len(types) > 0 {
		q = q.Where("media_type IN ?", types)
	}
	err := q.Group("collection_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, x := range rows {
		out[x.CollectionID] = x.N
	}
	return out, nil
}

func (r *repository) CollectionsContaining(ctx context.Context, ids []int64, mediaType string, mediaID int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	// 一条查询走主键 (collection_id, media_type, media_id), ⛔ 不逐个片单查
	var hit []int64
	err := r.db.WithContext(ctx).Model(&CollectionItem{}).
		Where("collection_id IN ? AND media_type = ? AND media_id = ?", ids, mediaType, mediaID).
		Pluck("collection_id", &hit).Error
	if err != nil {
		return nil, err
	}
	for _, id := range hit {
		out[id] = true
	}
	return out, nil
}

func (r *repository) InsertItem(ctx context.Context, it *CollectionItem) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// ⭐ 幂等, 与 InsertFollow 同理。
		res := tx.Exec(`INSERT IGNORE INTO collection_items (collection_id, media_type, media_id, added_at) VALUES (?, ?, ?, NOW())`,
			it.CollectionID, it.MediaType, it.MediaID)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		return touchCollection(tx, it.CollectionID)
	})
}

func (r *repository) DeleteItem(ctx context.Context, collectionID int64, mediaType string, mediaID int64) (int64, error) {
	var affected int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("collection_id = ? AND media_type = ? AND media_id = ?", collectionID, mediaType, mediaID).
			Delete(&CollectionItem{})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		affected = res.RowsAffected
		return touchCollection(tx, collectionID)
	})
	return affected, err
}

// touchCollection 把片单的更新时间改成现在: 列表按它排, 刚加入 / 移出过作品的排前面。
// ⭐ 只在成员真的变了时调 (重复加入、移出不在里面的都不算)。时间与改名、新建同一个来源 (gorm 的 NowFunc)。
func touchCollection(tx *gorm.DB, id int64) error {
	return tx.Model(&Collection{}).Where("id = ?", id).Update("updated_at", tx.NowFunc()).Error
}
