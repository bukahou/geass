package anime

import (
	"context"
	"errors"
	"github.com/bukahou/geass/internal/media/shared"

	"gorm.io/gorm"
)

// Repository 封装 anime 资源的所有数据访问 (主表 + 子表 + 关联表)。
//
// 设计约定:
//   - 找不到记录时返回 (nil, nil), 不算错误 (Go 习惯, 由 service 层用 == nil 判断)。
//   - 所有方法首参 ctx 用于 trace propagation 和取消传播。
//   - 列表方法都同时返回 (items, total, err), 一次查询拿到分页 + 总数。
//   - Tag 关联只返回 ID 列表 (ListTagIDsByAnimeID), 不返回 Tag struct,
//     避免 anime 包跨子包持有 tag 概念 (跟 tag 包通过 ID 解耦)。
type Repository interface {
	// GetByID 取单条 anime。找不到返回 (nil, nil)。
	GetByID(ctx context.Context, id int64) (*Anime, error)

	// ListByIDs 批量取, 用于 gateway / history / favorite 拼装详情场景。
	// 输入 ids 为空时返回空 slice。
	ListByIDs(ctx context.Context, ids []int64) ([]*Anime, error)

	// ListAll 全量分页, 默认按 release_date DESC 排序。
	ListAll(ctx context.Context, offset, limit int) ([]*Anime, int64, error)

	// ListByType 按动漫类型 (TV / Movie / OVA / ONA / Special) 精确匹配。
	ListByType(ctx context.Context, animeType string, offset, limit int) ([]*Anime, int64, error)

	// ListByStudio 按制作公司**模糊**匹配 (LIKE %studio%), 因为 studio 字段可能含
	// 复合名称 (如 "京都动画 / Kyoto Animation") 不便要求精确。
	ListByStudio(ctx context.Context, studio string, offset, limit int) ([]*Anime, int64, error)

	// ListBySeason 按季度精确匹配, season 格式如 "2024冬"。
	ListBySeason(ctx context.Context, season string, offset, limit int) ([]*Anime, int64, error)

	// ListByYear 按年份前缀匹配 season ("2024%" 命中 2024 全四季)。
	ListByYear(ctx context.Context, year string, offset, limit int) ([]*Anime, int64, error)

	// SearchByKeyword 跨 title_cn / title_jp / title_en 三列 OR 模糊匹配。
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Anime, int64, error)

	// ListOrderBy 按指定字段 DESC 排序分页 (热度榜 / 评分榜等)。
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Anime, int64, error)

	// ListByTagIDs 多 tag **AND** 语义 (必须同时包含所有指定 tag)。
	// 实现走子查询: SELECT anime_id FROM anime_tags WHERE tag_id IN (?)
	//   GROUP BY anime_id HAVING COUNT(DISTINCT tag_id) = ?。
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Anime, int64, error)

	// Query 全维度可组合筛选 (重构统一入口): 按 QueryFilter 非空字段动态叠加 AND 条件。
	Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*Anime, int64, error)

	// ListBySeasonAndTags 是 ListBySeason 和 ListByTagIDs 的组合 (AND)。
	ListBySeasonAndTags(ctx context.Context, season string, tagIDs []int64, offset, limit int) ([]*Anime, int64, error)

	// ListEpisodesByAnimeID 取某 anime 所有集, 按 episode_num 升序。
	ListEpisodesByAnimeID(ctx context.Context, animeID int64) ([]*Episode, error)

	// GetEpisodeByNum 取指定集。找不到返回 (nil, nil)。
	GetEpisodeByNum(ctx context.Context, animeID int64, episodeNum int32) (*Episode, error)

	// ListTagIDsByAnimeID 取关联的 tag ID 列表 (不含 Tag struct 详情)。
	ListTagIDsByAnimeID(ctx context.Context, animeID int64) ([]int64, error)

	// ListUsedTagIDs 取所有被【至少一部 anime 关联】过的 tag_id (去重)。
	// 只扫 anime_tags 关联表, 不碰 anime 主表 / tags 字典表 (守模块边界)。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数, 按 (count DESC, tag_id ASC)。
	// ⚠️ 第二排序键是稳定性用的 —— 否则同数标签的顺序会抖, 调用方"取前 N"跟着抖。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error)

	// ListUsedX 取主表某筛选维度的在用值 (去重排序, 喂前端筛选下拉)。
	ListUsedTypes(ctx context.Context) ([]string, error)
	ListUsedStudios(ctx context.Context) ([]string, error)
	ListUsedSeasons(ctx context.Context) ([]string, error)
	ListUsedYears(ctx context.Context) ([]string, error)

	// IncrementViewCount 原子自增 view_count。播放事件触发 (每次点开 +1)。
	IncrementViewCount(ctx context.Context, id int64) error

	// IncrementFavoriteCount 原子自增 favorite_count。用户收藏时触发。
	IncrementFavoriteCount(ctx context.Context, id int64) error

	// DecrementFavoriteCount 原子自减, 保底 0 (用 GREATEST 防止负数)。
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type repository struct {
	db *gorm.DB
}

// NewRepository 工厂构造。db 由 cmd/media/main.go 注入 (集中管理连接池)。
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// defaultOrder 列表的默认排序: 发布日倒序, 同一天按 id 倒序; 发布日为空的沉底。
//
// ⛔ 第二键 id DESC 不可省 (见 shared.StableOrder 的注释): 同一天发布的作品很多
// (2026-11-09 prod: AV 659 部只有 403 个不同日期), 只按一列排时同值行顺序任意,
// 翻页会跳行或重复, 且零报错。
var defaultOrder = shared.StableOrder(string(OrderByReleaseDate))

// ============ 单条查询 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*Anime, error) {
	var a Anime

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

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Anime, error) {
	if len(ids) == 0 {
		return []*Anime{}, nil
	}

	var items []*Anime

	query := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids))
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).Model(&Anime{})

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByType(ctx context.Context, animeType string, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("anime_type = ?", animeType)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByStudio(ctx context.Context, studio string, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("studio LIKE ?", shared.LikeContains(studio))

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListBySeason(ctx context.Context, season string, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("season = ?", season)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListByYear(ctx context.Context, year string, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("season LIKE ?", shared.LikePrefix(year))

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Anime, int64, error) {
	pattern := shared.LikeContains(keyword)

	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("title_cn LIKE ? OR title_jp LIKE ? OR title_en LIKE ?", pattern, pattern, pattern)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).Model(&Anime{})

	items, total, err := r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ============ Tag 关联筛选 ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Anime, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	// 子查询: 找出"同时拥有所有指定 tag" 的 anime_id (AND 语义靠 HAVING COUNT = N 实现)。
	subQuery := r.db.Table("anime_tags").
		Select("anime_id").
		Where("tag_id IN ?", tagIDs).
		Group("anime_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("id IN (?)", subQuery)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// QueryFilter 是 Query 的可组合筛选条件 (所有字段可选, 零值=不加该条件)。
type QueryFilter struct {
	TagIDs  []int64    // AND: 同时含全部 tag
	Type    string     // anime_type 精确
	Studio  string     // studio 模糊
	Season  string     // season 精确
	Year    string     // 年份 (season 前缀)
	Keyword string     // title 多列模糊
	OrderBy OrderField // 排序 (空=release_date)
}

// Query 按 QueryFilter 非空字段动态拼 WHERE (AND 组合)。
// 每个筛选维度跟对应的 ListByX 用同一套列/匹配方式 (type 精确 / studio 模糊 /
// season 精确 / year 前缀 / keyword 三列 OR / tag AND 子查询), 保证行为一致。
func (r *repository) Query(ctx context.Context, f QueryFilter, offset, limit int) ([]*Anime, int64, error) {
	base := r.db.WithContext(ctx).Model(&Anime{})

	if f.Type != "" {
		base = base.Where("anime_type = ?", f.Type)
	}
	if f.Studio != "" {
		base = base.Where("studio LIKE ?", shared.LikeContains(f.Studio))
	}
	if f.Season != "" {
		base = base.Where("season = ?", f.Season)
	}
	if f.Year != "" {
		base = base.Where("season LIKE ?", shared.LikePrefix(f.Year))
	}
	if f.Keyword != "" {
		p := shared.LikeContains(f.Keyword)
		base = base.Where("title_cn LIKE ? OR title_jp LIKE ? OR title_en LIKE ?", p, p, p)
	}
	if len(f.TagIDs) > 0 {
		subQuery := r.db.Table("anime_tags").
			Select("anime_id").
			Where("tag_id IN ?", f.TagIDs).
			Group("anime_id").
			Having("COUNT(DISTINCT tag_id) = ?", len(f.TagIDs))
		base = base.Where("id IN (?)", subQuery)
	}

	order := defaultOrder
	if f.OrderBy != "" {
		order = shared.StableOrder(string(f.OrderBy))
	}
	return r.listAndCount(base, offset, limit, order)
}

func (r *repository) ListBySeasonAndTags(ctx context.Context, season string, tagIDs []int64, offset, limit int) ([]*Anime, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListBySeason(ctx, season, offset, limit)
	}

	subQuery := r.db.Table("anime_tags").
		Select("anime_id").
		Where("tag_id IN ?", tagIDs).
		Group("anime_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("season = ?", season).
		Where("id IN (?)", subQuery)

	items, total, err := r.listAndCount(base, offset, limit, defaultOrder)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ============ 子表查询 (Episode) ============

func (r *repository) ListEpisodesByAnimeID(ctx context.Context, animeID int64) ([]*Episode, error) {
	var items []*Episode

	query := r.db.WithContext(ctx).
		Where("anime_id = ?", animeID).
		Order("episode_num ASC")
	err := query.Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *repository) GetEpisodeByNum(ctx context.Context, animeID int64, episodeNum int32) (*Episode, error) {
	var e Episode

	query := r.db.WithContext(ctx).
		Where("anime_id = ? AND episode_num = ?", animeID, episodeNum)
	err := query.Take(&e).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// ============ 关联查询 (Tag ID) ============

func (r *repository) ListTagIDsByAnimeID(ctx context.Context, animeID int64) ([]int64, error) {
	var ids []int64

	query := r.db.WithContext(ctx).
		Table("anime_tags").
		Where("anime_id = ?", animeID)
	err := query.Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 返回所有【至少被一部 anime 关联】的 tag_id (去重)。
// 只扫 anime_tags 关联表 (tag_id 在联合主键内, 覆盖索引扫描), 不碰 anime 主表 /
// tags 字典表 —— 守模块边界: tag 名字交由 tag 模块 ListByIDs 解析。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("anime_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTypes / Studios / Seasons / Years 取主表单值列的在用值 (去重排序)。
// 守"大后端小前端": 前端拿到干净的去重列表直接渲染下拉, 不自己聚合。

func (r *repository) ListUsedTypes(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&Anime{}).
		Where("anime_type IS NOT NULL AND anime_type <> ''").
		Distinct("anime_type").
		Order("anime_type").
		Pluck("anime_type", &out).Error
	return out, err
}

func (r *repository) ListUsedStudios(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&Anime{}).
		Where("studio IS NOT NULL AND studio <> ''").
		Distinct("studio").
		Order("studio").
		Pluck("studio", &out).Error
	return out, err
}

func (r *repository) ListUsedSeasons(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&Anime{}).
		Where("season IS NOT NULL AND season <> ''").
		Distinct("season").
		Order("season DESC").
		Pluck("season", &out).Error
	return out, err
}

// ListUsedYears 从 season 前 4 位派生年份 ("2025秋" → "2025"), 去重降序。
func (r *repository) ListUsedYears(ctx context.Context) ([]string, error) {
	var out []string
	err := r.db.WithContext(ctx).Model(&Anime{}).
		Where("season IS NOT NULL AND season <> ''").
		Distinct("LEFT(season, 4)").
		Order("LEFT(season, 4) DESC").
		Pluck("LEFT(season, 4)", &out).Error
	return out, err
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("id = ?", id)

	return query.UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	query := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	// GREATEST(... - 1, 0) 防止已经为 0 时减到负数 (业务约束: 收藏数永远 >= 0)。
	query := r.db.WithContext(ctx).
		Model(&Anime{}).
		Where("id = ?", id)

	return query.UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (跨方法复用的分页模板) ============

// listAndCount 是分页列表 + 总数的通用模板。
//
// Session(&gorm.Session{}) 关键作用: GORM v2 在 Count 之后会修改 base 的内部状态
// (清空 ORDER BY / OFFSET / LIMIT 等), Session({}) 创建独立 session 让 base 不被污染,
// 之后还能干净地调用 Find。这是 GORM v2 复用查询条件的标准模式。
func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Anime, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (同季度新番同日发布), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Anime
	var total int64

	// 第 1 次 SQL: 总数 (复用 base 的 WHERE 条件)
	countErr := base.Session(&gorm.Session{}).Count(&total).Error
	if countErr != nil {
		return nil, 0, countErr
	}

	// 第 2 次 SQL: 当前页 (复用 base + Order/Offset/Limit)
	findErr := shared.OmitDetailOnly(base.Session(&gorm.Session{})).
		Order(order).
		Offset(offset).
		Limit(limit).
		Find(&items).Error
	if findErr != nil {
		return nil, 0, findErr
	}

	return items, total, nil
}

// ListUsedTagCounts 见接口注释。
//
// ⛔ 表名是【常量】—— GORM 的 Table() 不转义表名, 接到外部输入上就是 SQL 注入。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCount, error) {
	return shared.ListUsedTagCounts(ctx, r.db, "anime_tags", limit)
}
