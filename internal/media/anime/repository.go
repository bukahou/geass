package anime

import (
	"context"
	"errors"
	"time"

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

	// ListEpisodesByAnimeID 取某 anime 所有集, 按 episode_num 升序。
	ListEpisodesByAnimeID(ctx context.Context, animeID int64) ([]*Episode, error)

	// ListTagIDsByAnimeID 取关联的 tag ID 列表 (不含 Tag struct 详情)。
	ListTagIDsByAnimeID(ctx context.Context, animeID int64) ([]int64, error)

	// ListUsedTagIDs 取所有被【至少一部 anime 关联】过的 tag_id (去重)。
	// 只扫 anime_tags 关联表, 不碰 anime 主表 / tags 字典表 (守模块边界)。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数, 按 (count DESC, tag_id ASC), 每个标签带配图
	// (评分最高那部的封面相对路径)。
	// ⚠️ 第二排序键是稳定性用的 —— 否则同数标签的顺序会抖, 调用方"取前 N"跟着抖。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)

	// ListReleaseYearCounts 各发行年份 (release_date) 的作品数, 年份升序。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)

	// ListTopStudios 作品最多的几个工作室, 计数口径与 ListByStudio 相同 (LIKE 包含匹配); 顺序见 studioRankOrders。
	ListTopStudios(ctx context.Context, limit int, order shared.FacetOrder) ([]StudioCount, error)

	// ListByFilter 组合筛选 (条件见 filterSource, 工作室匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Anime, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)

	// ListUsedSeasons 在用季度与每季作品数, 季度新到旧 (按字符串降序, 网关再按真实时间排)。
	ListUsedSeasons(ctx context.Context) ([]SeasonCount, error)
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
	base := dimColumns[shared.DimStudio].Where(r.db.WithContext(ctx).Model(&Anime{}), studio)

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
	// IsCompleted 是否完结; nil = 不加这个条件。在 WHERE 里筛 (分页与总数都是筛完的)。
	IsCompleted *bool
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
		base = dimColumns[shared.DimStudio].Where(base, f.Studio)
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
	if f.IsCompleted != nil {
		base = base.Where("is_completed = ?", *f.IsCompleted)
	}
	base = shared.WhereHasAllTags(base, r.db, "anime_tags", "anime_id", "id", f.TagIDs)

	order := defaultOrder
	if f.OrderBy != "" {
		order = shared.StableOrder(string(f.OrderBy))
	}
	return r.listAndCount(base, offset, limit, order)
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

// SeasonCount 一个在用季度与它的作品数。
type SeasonCount struct {
	Season string `gorm:"column:season"`
	Count  int32  `gorm:"column:n"`
}

// ListUsedSeasons / Years 取主表单值列的在用值 (去重排序)。
// 守"大后端小前端": 前端拿到干净的去重列表直接渲染下拉, 不自己聚合。
//
// ⭐ 季度带作品数: 一条 GROUP BY 拿全 —— 与 ListBySeason 同一个过滤口径 (season = ?),
// 所以这里的数与点进该季度后的总数一致。
func (r *repository) ListUsedSeasons(ctx context.Context) ([]SeasonCount, error) {
	var out []SeasonCount
	err := r.db.WithContext(ctx).Model(&Anime{}).
		Select("season, COUNT(*) AS n").
		Where("season IS NOT NULL AND season <> ''").
		Group("season").
		Order("season DESC").
		Scan(&out).Error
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

// tagImageSource 标签配图的取法: 动画没有横版剧照, 取封面。
//
// ⛔ 全是常量 —— 这几个名字会拼进 SQL。
var tagImageSource = shared.TagImageSource{
	JoinTable: "anime_tags", MediaTable: "anime", MediaFK: "anime_id", ImageExpr: "m.cover_url",
}

// ListUsedTagCounts 见接口注释。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	return shared.ListUsedTagCountsWithImage(ctx, r.db, tagImageSource, limit)
}

// ListReleaseYearCounts 见接口注释。⛔ 表名是常量。
func (r *repository) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return shared.ListReleaseYearCounts(ctx, r.db, "anime")
}

// StudioCount 一个工作室取值、它的作品数、以及配图 (评分最高那部的封面相对路径, 没有时为空串)。
type StudioCount struct {
	Studio string `gorm:"column:studio"`
	Count  int    `gorm:"column:n"`
	Image  string `gorm:"column:image_path"`
	// Latest 与 Count 同一批作品里最新的首播日 (release_date); nil = 都没有。
	Latest *time.Time `gorm:"column:latest"`
}

// studioRankOrders 两种顺序在 SQL 上的写法 —— 与 shared.FacetOrder 的定义相同 (其余类型在 Go 里排, 见 shared.AggregateFacetStats)。
// anime 的工作室排名留在 SQL: 计数是 LIKE 包含口径 (联合制作同时计入各家), 不是按值拆分; 同数时按列的排序规则比 studio。
// 最近更新按首播日 (release_date, 来自 Bangumi / AniList, 靠得住); 一部都没有首播日的排最后。
var studioRankOrders = map[shared.FacetOrder]string{
	shared.FacetOrderCount:  "x.n DESC, x.studio ASC",
	shared.FacetOrderLatest: "x.latest IS NULL, x.latest DESC, x.n DESC, x.studio ASC",
}

// studioMatch 是「作品 a 属于工作室取值 s」的判定, 与 ListByStudio 的 studio LIKE '%值%' 相同:
// 把 s.studio 里的通配符转义后做包含匹配。
//
// ⚠️ 转义用 '!' 作 ESCAPE 字符而不是反斜杠: 反斜杠在 SQL 字符串字面量里本身就要转义,
// 写进 REPLACE 的参数里很容易少一层; 换一个转义字符, 语义与 shared.LikeContains 一样 (按字面包含)。
const studioMatch = `a.studio LIKE CONCAT('%', REPLACE(REPLACE(REPLACE(s.studio, '!', '!!'), '%', '!%'), '_', '!_'), '%') ESCAPE '!'`

// ListTopStudios 见接口注释。
//
// 候选取值 = 表里出现过的每个 studio 原值 (联合制作 "A × B" 自己也是一个取值);
// 每个取值的作品数 = 拿它去 ListByStudio 查到的总数 (LIKE 包含匹配), 所以 "A" 的数里含 "A × B"。
// ⭐ 这样图块上的数字与点进 by-facet 看到的总数一致。
//
// 配图用窗口函数在同一条 SQL 里挑每个取值下评分最高 (同分 id 最大) 的那部 ——
// ⛔ 不用关联子查询 (TiDB 与 MySQL 对它的求值不同, 见 shared.ListUsedTagCountsWithImage)。
//
// ⭐ 成本: 候选取值 × 作品 的笛卡尔匹配, 实测 68 × 104, 可以忽略。
func (r *repository) ListTopStudios(ctx context.Context, limit int, order shared.FacetOrder) ([]StudioCount, error) {
	orderBy, ok := studioRankOrders[order]
	if !ok {
		return nil, shared.ErrFacetOrderUnknown
	}
	studios := r.db.Model(&Anime{}).
		Distinct("studio").
		Where("studio IS NOT NULL AND studio <> ''")
	matched := r.db.Table("(?) AS s", studios).
		Select("s.studio, a.cover_url AS image_path, " +
			"COUNT(*) OVER (PARTITION BY s.studio) AS n, " +
			"MAX(a.release_date) OVER (PARTITION BY s.studio) AS latest, " +
			"ROW_NUMBER() OVER (PARTITION BY s.studio ORDER BY a.rating DESC, a.id DESC) AS rn").
		Joins("JOIN anime AS a ON " + studioMatch)

	var out []StudioCount
	err := r.db.WithContext(ctx).
		Table("(?) AS x", matched).
		Select("x.studio, x.n, COALESCE(x.image_path, '') AS image_path, x.latest").
		Where("x.rn = 1").
		Order(orderBy).
		Limit(limit).
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ============ 组合筛选 ============

// dimColumns 各维度落在哪一列、怎么匹配 —— ListByStudio、Query 的工作室条件、组合筛选共用这一份。
// studio 是按字面包含 (联合制作 "A × B" 同时命中 A 与 B), 与 ListTopStudios 的计数口径相同。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimStudio: {Column: "studio", Match: shared.MatchContains},
}

// filterSource 组合筛选的表与列 (有评分列、有完结状态列)。⛔ 全是常量 —— 会拼进 SQL。
// 年份是 release_date 的年份 (与其余类型同一个表达式), ⛔ 不是 season 前缀。
var filterSource = shared.FilterSource{Table: "anime", TagTable: "anime_tags", TagFK: "anime_id", Rating: true, Completion: true}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Anime, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&Anime{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}
