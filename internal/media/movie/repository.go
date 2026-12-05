package movie

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/bukahou/geass/internal/media/shared"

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

	// ListTopDirectors 作品最多的几位导演; 每位的作品数 = 拿他去 ListByDirector 查到的总数。
	ListTopDirectors(ctx context.Context, limit int) ([]DirectorCount, error)

	// 主创 / 地区筛选: 三者都是逗号分隔多值列, 走 FIND_IN_SET 精确 token 匹配。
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
	return r.listByToken(ctx, "director", director, offset, limit)
}

func (r *repository) ListUsedDirectors(ctx context.Context) ([]string, error) {
	return r.listUsedTokens(ctx, "director")
}

func (r *repository) ListByActor(ctx context.Context, actor string, offset, limit int) ([]*Movie, int64, error) {
	return r.listByToken(ctx, "actors", actor, offset, limit)
}

func (r *repository) ListUsedActors(ctx context.Context) ([]string, error) {
	return r.listUsedTokens(ctx, "actors")
}

// 地区同样按 token 处理 —— 合拍片的 country 是 "US,GB" 这种多值,
// 选 "GB" 必须也能命中, LIKE 又会让 "US" 误命中 "USSR"。
func (r *repository) ListByCountry(ctx context.Context, country string, offset, limit int) ([]*Movie, int64, error) {
	return r.listByToken(ctx, "country", country, offset, limit)
}

func (r *repository) ListUsedCountries(ctx context.Context) ([]string, error) {
	return r.listUsedTokens(ctx, "country")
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

// listByToken 逗号分隔列的精确 token 筛选。
//
// 用 FIND_IN_SET 而非 LIKE '%x%': 后者会让 "张艺" 命中 "张艺谋"、"US" 命中 "USSR"。
// 前端的候选项来自对应的 used-* 接口, 传来的必然是完整 token。
func (r *repository) listByToken(ctx context.Context, column, token string, offset, limit int) ([]*Movie, int64, error) {
	base := r.base(ctx).Where("FIND_IN_SET(?, "+column+")", token)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// listUsedTokens 取某个逗号分隔列的全部在用单值 (去重排序)。
//
// DB 存的是 "克里斯托弗·诺兰,乔纳森·诺兰" 这样的串, 这里 SELECT DISTINCT 拿到原始串后
// 在 Go 里 split + 去重 + 排序, 返回干净的单值列表 —— 大后端小前端, 前端直接渲染下拉。
//
// column 只来自本文件的固定字面量 (director/actors/country), 不接受外部输入,
// 故拼进 SQL 无注入面。
func (r *repository) listUsedTokens(ctx context.Context, column string) ([]string, error) {
	var raw []string
	err := r.db.WithContext(ctx).Model(&Movie{}).
		Where(column+" IS NOT NULL AND "+column+" <> ''").
		Distinct(column).
		Pluck(column, &raw).Error
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})
	tokens := make([]string, 0, len(raw))
	for _, line := range raw {
		for _, t := range splitTokens(line) {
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

// splitTokens 把一格逗号分隔的多值拆成单值 (去两端空白、丢空项、同一格里的重复只留一个)。
//
// ⭐ used-* 清单与 ListTopDirectors 的计数共用这一个拆法 —— 两处拆得不一样,
// 清单里点进去的人与排名里的人就对不上。
// ⚠️ 下游筛选用 FIND_IN_SET (按逗号逐个精确比较, 不去空白): 只有库里逗号两侧没有空格时,
// 拆出来的每个值才能原样查到同样多的作品。2026-12-03 devdb 实测 movie.director 0 行带空格。
func splitTokens(line string) []string {
	parts := strings.Split(line, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, t := range parts {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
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

// DirectorCount 一位导演、他的作品数、以及配图 (他评分最高那部的横版剧照相对路径, 没有时取封面)。
type DirectorCount struct {
	Director string
	Count    int
	Image    string
}

// directorRow 是 ListTopDirectors 取回的一行 —— 只取计数与挑图要用的列。
type directorRow struct {
	ID          int64   `gorm:"column:id"`
	Director    string  `gorm:"column:director"`
	Rating      float64 `gorm:"column:rating"`
	BackdropURL string  `gorm:"column:backdrop_url"`
	CoverURL    string  `gorm:"column:cover_url"`
}

// ListTopDirectors 见接口注释。
//
// # 为什么在 Go 里数而不在 SQL 里数
//
// director 是逗号分隔的多值 ("A,B" 要给 A、B 各算一部)。MySQL / TiDB 没有把一格拆成多行的
// 内置函数 (没有 STRING_SPLIT / UNNEST, TiDB 也不支持 JSON_TABLE), 在 SQL 里拆要写递归 CTE
// 或数字辅助表 —— 难读, 且拆法会和 used-* 清单 (Go 的 splitTokens) 分成两份。
// 表很小 (实测 146 行), 取回来在 Go 里数更直白, 拆法也只有 splitTokens 一份。
func (r *repository) ListTopDirectors(ctx context.Context, limit int) ([]DirectorCount, error) {
	var rows []directorRow
	err := r.db.WithContext(ctx).Model(&Movie{}).
		Select("id, director, rating, backdrop_url, cover_url").
		Where("director IS NOT NULL AND director <> ''").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return topDirectors(rows, limit), nil
}

// topDirectors 按导演计数并挑配图, 顺序 (count DESC, director ASC), 取前 limit 个 (limit <= 0 不截)。
//
// 每位导演的配图 = 他的作品里评分最高 (同分 id 最大) 那部的横版剧照, 那部没有横版剧照时取封面 ——
// 与 SQL 侧标签配图的 ORDER BY rating DESC, id DESC 同一个挑法。
func topDirectors(rows []directorRow, limit int) []DirectorCount {
	type acc struct {
		count int
		best  directorRow
	}
	byName := map[string]*acc{}
	for _, row := range rows {
		for _, name := range splitTokens(row.Director) {
			a := byName[name]
			if a == nil {
				a = &acc{best: row}
				byName[name] = a
			} else if row.Rating > a.best.Rating || (row.Rating == a.best.Rating && row.ID > a.best.ID) {
				a.best = row
			}
			a.count++
		}
	}
	out := make([]DirectorCount, 0, len(byName))
	for name, a := range byName {
		img := a.best.BackdropURL
		if img == "" {
			img = a.best.CoverURL
		}
		out = append(out, DirectorCount{Director: name, Count: a.count, Image: img})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Director < out[j].Director
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
