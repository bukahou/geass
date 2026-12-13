package clip

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/namelist"

	"gorm.io/gorm"
)

// Repository 封装 clip 资源的数据访问。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*Clip, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Clip, error)

	ListAll(ctx context.Context, offset, limit int) ([]*Clip, int64, error)
	ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Clip, int64, error)
	// SearchByKeyword: title + actors 两列 OR 模糊。
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Clip, int64, error)

	// ListByTagIDs: AND 语义 — 同时含全部 tagIDs。
	ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Clip, int64, error)
	ListTagIDsByClipID(ctx context.Context, clipID int64) ([]int64, error)
	// ListUsedTagIDs 取所有被【至少一部 clip 关联】过的 tag_id (去重)。题材筛选去死标签。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCountsWithPick 在用标签 + 作品数 (口径同 shared.ListUsedTagCounts), 每个标签再带最新入库 (同刻 id 最大)那部的 id (配图用)。
	ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error)
	// ListFacetWorks / ListSummaryWorks / TagCountsOfIDs: 维度统计与维度页说明的素材 (见 av 同名方法)。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error)
	// ListByFilter 组合筛选 (条件见 filterSource, 维度匹配同 dimColumns); 调用方先 filterSource.Validate。
	ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Clip, int64, error)
	// CountFilterOptions 组合筛选各选项的作品数。⛔ 不缓存: 要与 ListByFilter 的总数实时一致。
	CountFilterOptions(ctx context.Context) (shared.FilterCounts, error)
	ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error)
	TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error)
	// ListSummaryWorksByTags 题材维度的说明素材: 同时含全部 tagIDs 的作品 (条件与 ListByTagIDs 相同)。
	ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error)

	// ListByActor: FIND_IN_SET 精确 token 匹配 (actors 逗号分隔, 不会子串误命中)。
	// tagIDs 非空时再按标签 AND 筛。
	ListByActor(ctx context.Context, actor string, tagIDs []int64, offset, limit int) ([]*Clip, int64, error)
	// ListUsedActors 取所有在用演员名 (单个, 去重排序)。后端 split 逗号, 前端纯消费。
	ListUsedActors(ctx context.Context) ([]string, error)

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

// 默认排序: created_at DESC, id DESC (clip 的 release_date 多为 NULL, 用入库时间更稳)。
// ⛔ 第二键 id DESC 不可省 (理由见 shared.StableOrder): 同一批导入的行入库时刻相同。
var defaultOrder = shared.StableOrder(string(OrderByCreatedAt))

// ============ 单条 / 批量 ============

func (r *repository) GetByID(ctx context.Context, id int64) (*Clip, error) {
	var c Clip
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repository) ListByIDs(ctx context.Context, ids []int64) ([]*Clip, error) {
	if len(ids) == 0 {
		return []*Clip{}, nil
	}
	var items []*Clip
	err := shared.OmitDetailOnly(r.db.WithContext(ctx).Where("id IN ?", ids)).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ============ 分页列表 ============

func (r *repository) ListAll(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
	base := r.db.WithContext(ctx).Model(&Clip{})
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListOrderBy(ctx context.Context, orderBy OrderField, offset, limit int) ([]*Clip, int64, error) {
	base := r.db.WithContext(ctx).Model(&Clip{})
	return r.listAndCount(base, offset, limit, shared.StableOrder(string(orderBy)))
}

func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Clip, int64, error) {
	pattern := shared.LikeContains(keyword)
	base := r.db.WithContext(ctx).
		Model(&Clip{}).
		Where("title LIKE ? OR actors LIKE ? OR maker LIKE ?", pattern, pattern, pattern)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// ============ Tag 关联筛选 (AND) ============

func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, offset, limit int) ([]*Clip, int64, error) {
	if len(tagIDs) == 0 {
		return r.ListAll(ctx, offset, limit)
	}

	// AND: 命中行 group 后 distinct tag 数 = 请求 tag 数, 即同时含全部。
	subQuery := r.db.Table("clip_tags").
		Select("clip_id").
		Where("tag_id IN ?", tagIDs).
		Group("clip_id").
		Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))

	base := r.db.WithContext(ctx).
		Model(&Clip{}).
		Where("id IN (?)", subQuery)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

func (r *repository) ListTagIDsByClipID(ctx context.Context, clipID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("clip_tags").
		Where("clip_id = ?", clipID).
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ListUsedTagIDs 只扫 clip_tags 关联表 (覆盖索引), 不碰主表 / tags 字典表 (守模块边界)。
func (r *repository) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).
		Table("clip_tags").
		Distinct("tag_id").
		Pluck("tag_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ============ 演员筛选 (clip 独有) ============

// ListByActor 用 FIND_IN_SET 做逗号 token 精确匹配 — actors='A,B,C' 选 'B' 命中,
// 不会像 LIKE '%B%' 那样误命中 'Bob'。前端从 used-actors 下拉选确切名字。
func (r *repository) ListByActor(ctx context.Context, actor string, tagIDs []int64, offset, limit int) ([]*Clip, int64, error) {
	base := dimColumns[shared.DimActor].Where(r.db.WithContext(ctx).Model(&Clip{}), actor)
	base = shared.WhereHasAllTags(base, r.db, "clip_tags", "clip_id", "id", tagIDs)
	return r.listAndCount(base, offset, limit, defaultOrder)
}

// dimColumns 各维度落在哪一列、怎么匹配 —— ListByActor、维度统计、维度页说明共用这一份。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimActor: {Column: "actors", Match: shared.MatchCommaSet, Sep: namelist.Comma, Person: true},
}

// facetSource 维度统计的取数列。
// ⚠️ 短剧的发行日不可靠: 「最新一部」按入库排, 年份写 0 (不给年份跨度)。
var facetSource = shared.FacetSource{
	Table: "clip", CoverExpr: "cover_url", YearExpr: "0",
	VolumeExpr: "0", MakerExpr: "''", OrderExpr: defaultOrder,
	// 最近更新按入库日: 短剧的发行日不可靠 (与配图按最新入库同一理由)。
	LatestExpr: shared.CreatedAtSiteDateSQL,
}

// summarySource 维度页说明的取数列: 不给年份跨度 (理由同上); 一起出演的人从 actors 拆。
var summarySource = shared.SummarySource{
	Table: "clip", IDColumn: "id", YearExpr: "0",
	MakerExpr: "maker", CastExpr: "actors", CastSep: namelist.Comma,
	TagTable: "clip_tags", TagFK: "clip_id",
}

// ListUsedActors 取在用演员名 (单个, 去重排序)。
// DB 存的是逗号串 (actors='Nana,Mika'), 这里 SELECT DISTINCT actors 拿到原始串,
// 再在 Go 里按逗号 split + 去重 + 排序, 返回干净的单个演员名 (大后端小前端, 前端直接渲染)。
func (r *repository) ListUsedActors(ctx context.Context) ([]string, error) {
	var raw []string
	err := r.db.WithContext(ctx).
		Model(&Clip{}).
		Where("actors IS NOT NULL AND actors <> ''").
		Distinct("actors").
		Pluck("actors", &raw).Error
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})
	actors := make([]string, 0, len(raw))
	for _, line := range raw {
		for _, name := range strings.Split(line, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			actors = append(actors, name)
		}
	}
	sort.Strings(actors)
	return actors, nil
}

// ============ 统计变更 (原子自增/自减) ============

func (r *repository) IncrementViewCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Clip{}).Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *repository) IncrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Clip{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error
}

func (r *repository) DecrementFavoriteCount(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Clip{}).Where("id = ?", id).
		UpdateColumn("favorite_count", gorm.Expr("GREATEST(favorite_count - 1, 0)")).Error
}

// ============ 内部辅助 (分页模板, 复用 base 的 WHERE) ============

func (r *repository) listAndCount(base *gorm.DB, offset, limit int, order string) ([]*Clip, int64, error) {
	// 追加唯一 tiebreaker: 排序列同值密集时 (批量导入同一时刻入库), 无 id 兜底会导致 OFFSET 翻页重复+跳行
	order += ", id DESC"

	var items []*Clip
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

// ListUsedTagCountsWithPick 见接口注释。挑的是最新入库 (同刻 id 最大)那部。
func (r *repository) ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]shared.TagCountPick, error) {
	return shared.ListUsedTagCountsWithPick(ctx, r.db, shared.TagPickSource{
		JoinTable: "clip_tags", MediaTable: "clip", MediaFK: "clip_id",
		OrderExpr: "m.created_at DESC, m.id DESC",
	}, limit)
}

// ListFacetWorks 维度统计的素材。不支持的维度返回 shared.ErrDimUnsupported。
func (r *repository) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListFacetWorks(ctx, r.db, facetSource, col)
}

// ListSummaryWorks 维度页说明的素材 (条件与 ListBy<维度> 相同)。
func (r *repository) ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListSummaryWorks(ctx, r.db, summarySource, col, value)
}

// TagCountsOfIDs 这些作品身上的标签 + 作品数。
func (r *repository) TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error) {
	return shared.TagCountsOfIDs(ctx, r.db, summarySource.TagTable, summarySource.TagFK, ids, exclude, limit)
}

// ListSummaryWorksByTags 见接口注释。
func (r *repository) ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error) {
	return shared.ListSummaryWorksByTags(ctx, r.db, summarySource, tagIDs)
}

// ============ 组合筛选 ============

// filterSource 组合筛选的表与列 (没有评分列)。⛔ 全是常量 —— 会拼进 SQL。
var filterSource = shared.FilterSource{Table: "clip", TagTable: "clip_tags", TagFK: "clip_id", Rating: false}

// ListByFilter 见接口注释。
func (r *repository) ListByFilter(ctx context.Context, f shared.Filter, offset, limit int) ([]*Clip, int64, error) {
	base := filterSource.Where(r.db.WithContext(ctx).Model(&Clip{}), r.db, dimColumns, f)
	return r.listAndCount(base, offset, limit, filterSource.Order(f.Sort))
}

// CountFilterOptions 见接口注释。
func (r *repository) CountFilterOptions(ctx context.Context) (shared.FilterCounts, error) {
	return filterSource.CountFilterOptions(ctx, r.db)
}
