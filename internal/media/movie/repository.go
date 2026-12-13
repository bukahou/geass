package movie

import (
	"context"
	"errors"
	"sort"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/namelist"

	"gorm.io/gorm"
)

// Repository 封装 movie 资源的数据访问。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*Movie, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Movie, error)

	ListAll(ctx context.Context, offset, limit int) ([]*Movie, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Movie, int64, error)
	// SearchByKeyword: 中文名 / 原名 / 导演 / 主演 四列 OR 模糊。
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Movie, int64, error)

	// ListByTagIDs: AND 语义 — 同时含全部 tagIDs。
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Movie, int64, error)
	ListTagIDsByMovieID(ctx context.Context, movieID int64) ([]int64, error)
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数, 按 (count DESC, tag_id ASC)。
	// ⚠️ 第二排序键是稳定性用的 —— 否则同数标签的顺序会抖, 调用方"取前 N"跟着抖。
	// 每个标签带配图 (评分最高那部的横版剧照相对路径, 没有时取封面)。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)

	// ListReleaseYearCounts 各上映年份 (release_date) 的作品数, 年份升序。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)

	// ListFacetWorks 维度统计的素材: 这一维度有值的全部作品的窄行, 评分最高在前 (配图取最前且有图的那部)。
	// 每个取值的作品数 = 拿它去对应的 ListBy<维度> 查到的总数 (两边共用 dimColumns 的匹配规则)。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error)
	// ListByFilter 组合筛选 (条件见 filterSource, 维度匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Movie, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)

	// 主创 / 地区筛选: 三者都是逗号分隔多值列, 有一项相等即算 (匹配规则见 dimColumns)。
	ListByDirector(ctx context.Context, director string, offset, limit int) ([]*Movie, int64, error)
	ListUsedDirectors(ctx context.Context) ([]string, error)
	ListByActor(ctx context.Context, actor string, offset, limit int) ([]*Movie, int64, error)
	ListUsedActors(ctx context.Context) ([]string, error)
	ListByCountry(ctx context.Context, country string, offset, limit int) ([]*Movie, int64, error)
	ListUsedCountries(ctx context.Context) ([]string, error)

	ListByYear(ctx context.Context, year string, offset, limit int) ([]*Movie, int64, error)
	ListUsedYears(ctx context.Context) ([]string, error)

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

// dimColumns 各维度落在哪一列、怎么匹配 —— ListBy<维度>、维度统计、used-* 清单共用这一份。
//
// ⭐ 三列都是逗号多值: 匹配是「有一项相等」(逗号两侧空白不计), 计数与清单按 namelist.Split 拆 (去两侧空白、
// 同一格重复的只算一次) —— 拆出来的每个值原样查回去, 查到的部数就是计数。
// 「相等」按字节比 (表的排序规则是 utf8mb4_bin), 与按原串分组的计数一致。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimDirector: {Column: "director", Match: shared.MatchCommaSet, Sep: namelist.Comma, Person: true},
	shared.DimActor:    {Column: "actors", Match: shared.MatchCommaSet, Sep: namelist.Comma, Person: true},
	shared.DimCountry:  {Column: "country", Match: shared.MatchCommaSet, Sep: namelist.Comma},
}

// facetSource 维度统计的取数列: 配图是横版剧照 (没有时取封面), 挑评分最高 (同分 id 最大) 且有图的那部;
// 年份跨度不给 (契约里只有私密类型给)。
var facetSource = shared.FacetSource{
	Table: "movie", CoverExpr: "COALESCE(NULLIF(backdrop_url, ''), cover_url)", YearExpr: "0",
	VolumeExpr: "0", MakerExpr: "''", OrderExpr: "rating DESC, id DESC",
	// 最近更新按上映日 (来自 TMDb, 靠得住)。
	LatestExpr: "release_date",
}

// 默认排序: 上映日期倒序 (电影的天然序), 同一天按 id 倒序。
// MySQL DESC 下 NULL 排最后, 所以无上映日期的条目自动沉底, 无需额外处理。
// ⛔ 第二键 id DESC 不可省, 理由见 shared.StableOrder。
var defaultOrder = shared.StableOrder(string(OrderByReleaseDate))

// ============ 单条 / 批量 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*Movie, error) {
	var m Movie
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Movie, error) {
	if len(ids) == 0 {
		return []*Movie{}, nil
	}
	var items []*Movie
	if err := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids)).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
	return r.listAndCount(r.base(ctx), offset, limit, defaultOrder)
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Movie, int64, error) {
	return r.listAndCount(r.base(ctx), offset, limit, shared.StableOrder(string(orderBy)))
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Movie, int64, error) {
	pattern := shared.LikeContains(keyword)
	base := r.base(ctx).Where(
		"title_cn LIKE ? OR title_original LIKE ? OR director LIKE ? OR actors LIKE ?",
		pattern, pattern, pattern, pattern)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// ============ Tag 关联筛选 (AND) ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Movie, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	// AND: 命中行 group 后 distinct tag 数 = 请求 tag 数, 即同时含全部。
	subQuery := r.db.Table("movie_tags").
		Select("movie_id").
		Where("tag_id IN ?", tagIDs).
		Group("movie_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	return r.listAndCount(r.base(ctx).Where("id IN (?)", subQuery), offset, limit, defaultOrder)
}

func (r *repository) ListTagIDsByMovieID(ctx context.Context, movieID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Table("movie_tags").
		Where("movie_id = ?", movieID).
		Pluck("tag_id", &ids).Error
	return ids, err
}

// ListUsedTagIDs 只扫 movie_tags 关联表 (覆盖索引), 不碰主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Table("movie_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	return ids, err
}

// ============ 主创 / 地区筛选 (三列同构: 逗号分隔多值) ============

func (r *repository) ListByDirector(ctx context.Context, director string, offset, limit int) ([]*Movie, int64, error) {
	return r.listByDim(ctx, shared.DimDirector, director, offset, limit)
}

func (r *repository) ListUsedDirectors(ctx context.Context) ([]string, error) {
	return r.listUsedTokens(ctx, shared.DimDirector)
}

func (r *repository) ListByActor(ctx context.Context, actor string, offset, limit int) ([]*Movie, int64, error) {
	return r.listByDim(ctx, shared.DimActor, actor, offset, limit)
}

func (r *repository) ListUsedActors(ctx context.Context) ([]string, error) {
	return r.listUsedTokens(ctx, shared.DimActor)
}

// 地区同样按 token 处理 —— 合拍片的 country 是 "US,GB" 这种多值,
// 选 "GB" 必须也能命中, LIKE 又会让 "US" 误命中 "USSR"。
func (r *repository) ListByCountry(ctx context.Context, country string, offset, limit int) ([]*Movie, int64, error) {
	return r.listByDim(ctx, shared.DimCountry, country, offset, limit)
}

func (r *repository) ListUsedCountries(ctx context.Context) ([]string, error) {
	return r.listUsedTokens(ctx, shared.DimCountry)
}

// ListFacetWorks 见接口注释。不支持的维度返回 shared.ErrDimUnsupported。
func (r *repository) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListFacetWorks(ctx, r.db, facetSource, col)
}

// ============ 年份筛选 ============

func (r *repository) ListByYear(ctx context.Context, year string, offset, limit int) ([]*Movie, int64, error) {
	base := r.base(ctx).Where("YEAR(release_date) = ?", year)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListUsedYears(ctx context.Context) ([]string, error) {
	var years []string
	err := r.db.WithContext(ctx).Model(&Movie{}).
		Where("release_date IS NOT NULL").
		Distinct("YEAR(release_date)").
		Order("YEAR(release_date) DESC").
		Pluck("YEAR(release_date)", &years).Error
	return years, err
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Movie{}).Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Movie{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Movie{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 ============

func (r *repository) base(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Model(&Movie{})
}

// listByDim 维度筛选的分页模板 (匹配规则见 dimColumns)。
//
// 用「有一项相等」而非 LIKE '%x%': 后者会让 "张艺" 命中 "张艺谋"、"US" 命中 "USSR"。
// 前端的候选项来自对应的 used-* 接口或维度统计, 传来的必然是完整的一项。
func (r *repository) listByDim(ctx context.Context, dim shared.FacetDim, value string, offset, limit int) ([]*Movie, int64, error) {
	return r.listAndCount(dimColumns[dim].Where(r.base(ctx), value), offset, limit, defaultOrder)
}

// listUsedTokens 取某个逗号分隔列的全部在用单值 (去重排序)。
//
// DB 存的是 "克里斯托弗·诺兰,乔纳森·诺兰" 这样的串, 这里 SELECT DISTINCT 拿到原始串后
// 在 Go 里拆开 + 去重 + 排序, 返回干净的单值列表 —— 大后端小前端, 前端直接渲染下拉。
// ⭐ 拆法是 dimColumns 的 Values (与维度统计的计数同一个), 清单里点进去的人与排名里的人对得上。
func (r *repository) listUsedTokens(ctx context.Context, dim shared.FacetDim) ([]string, error) {
	col := dimColumns[dim]
	var raw []string
	err := r.db.WithContext(ctx).Model(&Movie{}).
		Where(col.Column+" IS NOT NULL AND "+col.Column+" <> ''").
		Distinct(col.Column).
		Pluck(col.Column, &raw).Error
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})
	tokens := make([]string, 0, len(raw))
	for _, line := range raw {
		for _, t := range col.Values(line) {
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			tokens = append(tokens, t)
		}
	}
	sort.Strings(tokens)
	return tokens, nil
}

// listAndCount 分页模板, 复用 base 的 WHERE。
func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Movie, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (同日上映 / 评分相同 / 批量导入),
	// 无 id 兜底会导致 OFFSET 翻页重复+跳行。
	order += ", id DESC"

	var items []*Movie
	var total int64

	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	// ⭐ Omit 加在取列表的这一条上 (计数用不到列清单): 列表卡片不显示简介, 见 shared.DetailOnlyColumns
	if err := shared.OmitDetailOnly(base.Session(&gorm.Session{})).
		Order(order).Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// tagImageSource 标签配图的取法: 横版剧照优先, 没有 (NULL 或空串) 时取封面。
//
// ⛔ 全是常量 —— 这几个名字会拼进 SQL。
var tagImageSource = shared.TagImageSource{
	JoinTable: "movie_tags", MediaTable: "movie", MediaFK: "movie_id",
	ImageExpr: "COALESCE(NULLIF(m.backdrop_url, ''), m.cover_url)",
}

// ListUsedTagCounts 见接口注释。
func (r *repository) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	return shared.ListUsedTagCountsWithImage(ctx, r.db, tagImageSource, limit)
}

// ListReleaseYearCounts 见接口注释。⛔ 表名是常量。
func (r *repository) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return shared.ListReleaseYearCounts(ctx, r.db, "movie")
}

// ============ 组合筛选 ============

// filterSource 组合筛选的表与列 (有评分列, 可按评分排)。⛔ 全是常量 —— 会拼进 SQL。
var filterSource = shared.FilterSource{Table: "movie", TagTable: "movie_tags", TagFK: "movie_id", Rating: true}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Movie, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&Movie{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}
