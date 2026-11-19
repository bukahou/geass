package album

import (
	"context"
	"errors"

	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 album + track 的数据访问。
//
// Album / Track 混合在一个 Repository (业务强绑定, Java 旧版也是这么做的)。
type Repository interface {
	// Album: 单条 + 列表
	GetAlbumByID(ctx context.Context, id int64) (*Album, error)
	ListAlbumsByIDs(ctx context.Context, ids []int64) ([]*Album, error)
	ListAlbums(ctx context.Context, offset, limit int) ([]*Album, int64, error)
	ListAlbumsByCategory(ctx context.Context, category string, offset, limit int) ([]*Album, int64, error)
	// ListUsedCategories 取主表在用分类 (去重排序), 喂前端筛选下拉。
	ListUsedCategories(ctx context.Context) ([]string, error)
	// Query 可组合筛选 (重构统一入口): 按非空字段动态叠加 AND 条件 (album 无 tag)。
	Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*Album, int64, error)
	SearchAlbumsByArtist(ctx context.Context, artist string, offset, limit int) ([]*Album, int64, error)
	SearchAlbumsByTitle(ctx context.Context, title string, offset, limit int) ([]*Album, int64, error)
	ListAlbumsByOrder(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Album, int64, error)
	RandomAlbums(ctx context.Context, limit int) ([]*Album, error)

	// Album: 统计变更
	IncrementAlbumPlayCount(ctx context.Context, id int64) error
	IncrementAlbumFavoriteCount(ctx context.Context, id int64) error
	DecrementAlbumFavoriteCount(ctx context.Context, id int64) error

	// Track: 单条 + 列表
	GetTrackByID(ctx context.Context, id int64) (*Track, error)
	ListTracksByAlbumID(ctx context.Context, albumID int64) ([]*Track, error)
	SearchTracksByTitle(ctx context.Context, title string, offset, limit int) ([]*Track, int64, error)
	RandomTracks(ctx context.Context, limit int) ([]*Track, error)

	// Track: 统计变更
	IncrementTrackPlayCount(ctx context.Context, id int64) error
	IncrementTrackFavoriteCount(ctx context.Context, id int64) error
	DecrementTrackFavoriteCount(ctx context.Context, id int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// ============ Album: 单条查询 ============

func (r *repository) GetAlbumByID(ctx context.Context, id int64) (*Album, error) {
	var a Album

	query := r.db.WithContext(ctx).Where("id = ?", id)
	err := query.Take(&a).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repository) ListAlbumsByIDs(ctx context.Context, ids []int64) ([]*Album, error) {
	if len(ids) == 0 {
		return []*Album{}, nil
	}

	var items []*Album

	query := r.db.WithContext(ctx).Where("id IN ?", ids)
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ Album: 分页列表 ============

func (r *repository) ListAlbums(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
	base := r.db.WithContext(ctx).Model(&Album{})

	items, total, err := r.listAlbumsAndCount(base, offset, limit, "created_at DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListAlbumsByCategory(ctx context.Context, category string, offset, limit int) ([]*Album, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Album{}).
		Where("category = ?", category)

	items, total, err := r.listAlbumsAndCount(base, offset, limit, "created_at DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListUsedCategories 取 albums 在用分类 (去重排序)。
func (r *repository) ListUsedCategories(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&Album{}).
		Where("category IS NOT NULL AND category <> ''").
		Distinct("category").
		Order("category").
		Pluck("category", &out).Error
	return out, err
}

// QueryFilter 是 Query 的可组合筛选条件 (所有字段可选, 零值=不加该条件)。album 无 tag。
type QueryFilter struct {
	Category string     // category 精确
	Keyword  string     // artist/title 模糊
	OrderBy  OrderField // 排序 (空=created_at)
}

// Query 按 QueryFilter 非空字段动态拼 WHERE (AND 组合)。
func (r *repository) Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*Album, int64, error) {
	base := r.db.WithContext(ctx).Model(&Album{})

	if f.Category != "" {
		base = base.Where("category = ?", f.Category)
	}
	if f.Keyword != "" {
		p := shared.LikeContains(f.Keyword)
		base = base.Where("artist LIKE ? OR title LIKE ?", p, p)
	}

	order := "created_at DESC"
	if f.OrderBy != "" {
		order = shared.StableOrder(string(f.OrderBy))
	}
	return r.listAlbumsAndCount(base, offset, limit, order)
}

func (r *repository) SearchAlbumsByArtist(ctx context.Context, artist string, offset, limit int) ([]*Album, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Album{}).
		Where("artist LIKE ?", shared.LikeContains(artist))

	items, total, err := r.listAlbumsAndCount(base, offset, limit, "play_count DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SearchAlbumsByTitle(ctx context.Context, title string, offset, limit int) ([]*Album, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Album{}).
		Where("title LIKE ?", shared.LikeContains(title))

	items, total, err := r.listAlbumsAndCount(base, offset, limit, "play_count DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListAlbumsByOrder(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Album, int64, error) {
	base := r.db.WithContext(ctx).Model(&Album{})

	items, total, err := r.listAlbumsAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RandomAlbums: ORDER BY RAND() 在小表 (~100 条) 性能足够。
func (r *repository) RandomAlbums(ctx context.Context, limit int) ([]*Album, error) {
	if limit < 1 {
		limit = 10
	}

	var items []*Album

	query := r.db.WithContext(ctx).
		Order("RAND()").
		Limit(limit)
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ Album: 统计变更 ============

func (r *repository) IncrementAlbumPlayCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Album{}).
		Where("id = ?", id)

	return query.UpdateColumn("play_count", gorm.Expr("play_count + 1")).Error
}

func (r *repository) IncrementAlbumFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Album{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementAlbumFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Album{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ Track: 单条查询 ============

func (r *repository) GetTrackByID(ctx context.Context, id int64) (*Track, error) {
	var t Track

	query := r.db.WithContext(ctx).Where("id = ?", id)
	err := query.Take(&t).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *repository) ListTracksByAlbumID(ctx context.Context, albumID int64) ([]*Track, error) {
	var items []*Track

	query := r.db.WithContext(ctx).
		Where("album_id = ?", albumID).
		Order("track_num ASC")
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ Track: 分页列表 ============

func (r *repository) SearchTracksByTitle(ctx context.Context, title string, offset, limit int) ([]*Track, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Track{}).
		Where("title LIKE ?", shared.LikeContains(title))

	items, total, err := r.listTracksAndCount(base, offset, limit, "play_count DESC")
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RandomTracks: ORDER BY RAND() 在小表 (~300 条) 性能足够。
func (r *repository) RandomTracks(ctx context.Context, limit int) ([]*Track, error) {
	if limit < 1 {
		limit = 10
	}

	var items []*Track

	query := r.db.WithContext(ctx).
		Order("RAND()").
		Limit(limit)
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ Track: 统计变更 ============

func (r *repository) IncrementTrackPlayCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Track{}).
		Where("id = ?", id)

	return query.UpdateColumn("play_count", gorm.Expr("play_count + 1")).Error
}

func (r *repository) IncrementTrackFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Track{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementTrackFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Track{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (Album / Track 各自的分页模板) ============

// listAlbumsAndCount 分页 + 总数模板, Album 专用 (返回类型 []*Album)。
func (r *repository) listAlbumsAndCount(base *gorm.DB, offset, limit int, order string) ([]*Album, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (created_at 同批导入 / play_count 大量为 0), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Album
	var total int64

	// 第 1 次 SQL: 总数 (复用 base 的 WHERE 条件)
	countErr := base.Session(&gorm.Session{}).Count(&total).Error
	if countErr != nil {
		return nil, 0, countErr
	}

	// 第 2 次 SQL: 当前页 (复用 base + Order/Offset/Limit)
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

// listTracksAndCount 分页 + 总数模板, Track 专用 (Go 泛型 1.18+ 可重构但当前用类型直拷)。
func (r *repository) listTracksAndCount(base *gorm.DB, offset, limit int, order string) ([]*Track, int64, error) {
	// 追加唯一 tiebreaker: play_count 大量为 0 (同值密集), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Track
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
