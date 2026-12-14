package voice

import (
	"context"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/namelist"
	"github.com/bukahou/geass/pkg/gormdb"
)

// Repository 封装 voice 资源的数据访问。
type Repository interface {
	GetByID(ctx context.Context, id int64) (*Voice, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Voice, error)
	// ⚠️ 过滤条件全为零值 = 不过滤 (向后兼容)。
	ListOrderBy(ctx context.Context, orderBy OrderField, f ListFilter, offset, limit int) ([]*Voice, int64, error)
	// ListBySeries / ListByAuthor: tagIDs 非空时再按标签 AND 筛。
	// ListBySeries 的 studio: 非 nil (含空串 = 没有出品方) 时按 (出品方, 系列名) 认; nil = 只按系列名。
	ListBySeries(ctx context.Context, series string, studio *string, tagIDs []int64, offset, limit int) ([]*Voice, int64, error)
	ListByAuthor(ctx context.Context, author string, tagIDs []int64, offset, limit int) ([]*Voice, int64, error)
	// ListByAnyAuthor 作者串里含 names 任一位的, 去掉 excludeID 与系列 exclude 的各集 (作品页「其它音声」); 总数按类型拆开给。
	ListByAnyAuthor(ctx context.Context, names []string, excludeID int64, exclude SeriesKey, offset, limit int) ([]*Voice, TypeCounts, error)
	// ListSeriesEpisodes 有系列名的全部音声的窄行 (系列清单的素材), 按 (出品方, 系列名, 集号, id) 排。
	ListSeriesEpisodes(ctx context.Context) ([]SeriesEpisode, error)
	// ListEpisodes 全部音声 (含单篇) 的窄行 (随机播放的素材), 顺序同 ListSeriesEpisodes; 单篇的系列名为空串。
	ListEpisodes(ctx context.Context) ([]SeriesEpisode, error)
	// ListStudioSeasonCounts 每个 (出品方, 季, 类型) 的作品数 (出品方清单与系列分组的素材)。
	ListStudioSeasonCounts(ctx context.Context) ([]StudioSeasonCount, error)
	// ListFacetWorks / ListSummaryWorks / TagCountsOfIDs: 维度统计与维度页说明的素材 (见 av 同名方法)。
	// ListFacetWorks 的 voiceType 非空时只取这一类的 (每集按自己的类型); 空串 = 不过滤。
	ListFacetWorks(ctx context.Context, dim shared.FacetDim, voiceType string) ([]shared.FacetWork, error)
	ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error)
	TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error)
	// ListSummaryWorksByTags 题材维度的说明素材: 同时含全部 tagIDs 的作品 (条件与 ListByTagIDs 相同)。
	ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error)
	SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Voice, int64, error)
	ListByTagIDs(ctx context.Context, tagIDs []int64, voiceType string, offset, limit int) ([]*Voice, int64, error)
	ListTagIDsByVoiceID(ctx context.Context, voiceID int64) ([]int64, error)
	ListUsedTagCounts(ctx context.Context, voiceType string, limit int) ([]shared.TagCount, error)
	// ListTagPairs 这一类 (每集按自己的类型) 各集挂的标签, 每个 (集, 标签) 一行 (组合筛选的素材)。
	ListTagPairs(ctx context.Context, voiceType string) ([]TagPair, error)
}

// omitColumns 任何查询都不读的列。
//
// ⭐ 与其余资源的 shared.OmitDetailOnly【刻意不同】:
//   - 那边剔的是 description (列表不显示简介), 而 voice 的列表【就要简介全文】
//   - 这边剔的是 audio_fingerprint —— 单行约 115KB, 只给查重用, 对外永远不需要
//
// ⛔ 不要换成 OmitDetailOnly, 那会让列表上的简介全部消失。
var omitColumns = []string{"audio_fingerprint"}

// orderLatest 默认排序: 最新入库在前。搜索仍用它 (搜索结果本来就不成系列)。
var orderLatest = shared.StableOrder(string(OrderByCreatedAt))

// ===== 系列聚合排序 (用户 2026-09-16 裁定) =====
//
// ⭐ 问题: 音声按入库倒序时, 9 个系列里 8 个是【倒着】的 ——「上/下」两集全部"下"在前;
// 「舅妈的诱惑」更是 4→1→3→2, 因为那几集的入库时刻被别的作品插断了。
//
// ⭐ 解法: 排序单位从「一集」换成「一个系列」——
// 最近加的那个系列排最前, 但你从第 1 集开始读。单作视为只有一件的组, 自然混在组序里。
// ⭐ 系列 = (出品方, 系列名) (见 SeriesKey): 别家的同名系列是另一组。
//
// ⚠️⚠️ 末尾那个 voice.id ASC 是【第二稳定键】, ⛔ 不能省:
// 没有它, 同刻导入的行在组内顺序任意, 而本端点是 offset 游标分页 ⇒ 翻页会跳行或重复。
// (与当初给 recentCards 补 id DESC 是同一件事。)
//
// ⛔ JOIN 只挂在【取数】那一侧, ⛔ 不挂在 Count 上: 计数不需要它, 挂上去白算一次聚合。
const seriesGroupJoin = "LEFT JOIN (SELECT " + studioKeyInner + " AS studio_key, series, MAX(created_at) AS mx, MAX(id) AS mid " +
	"FROM voice WHERE series IS NOT NULL AND series <> '' GROUP BY " + seriesKeyInner + ") g " +
	"ON g.series = voice.series AND g.studio_key = " + studioKey

// 小系列身份 (出品方, 系列名) 在 SQL 里的写法 —— 分组、门槛、同一系列、「其它音声」共用这一份。
// ⭐ NULL 与空串都算「没有出品方」, 归成同一个空串键 (Go 侧读出来也都是空串)。
// studioKey 用于主查询 (带表名, 防 JOIN 下歧义); *Inner 用于子查询 (只指子查询自己的 voice)。
const (
	studioKey      = "COALESCE(voice.studio, '')"
	studioKeyInner = "COALESCE(studio, '')"
	seriesKeyInner = studioKeyInner + ", series"
)

const seriesGroupedOrder = "IFNULL(g.mx, voice.created_at) DESC, IFNULL(g.mid, voice.id) DESC, " + episodeOrder

// episodeOrder 系列内的先后: 集号正序, 没有集号的排最后, 同号按 id 正序。
//
// ⭐ 系列内的顺序只这一份 —— 全部音声 (组内)、ListBySeries (作品页的「同一系列」与维度页)、系列清单的「第一集」都用它。
// ⚠️ MySQL 的 ASC 把 NULL 排在最前: 不写 IS NULL 那一键, 两集没有集号的 (devdb「性感妈妈」) 会排在第 1 集前面,
// 系列清单也会把它当成第一集。
const episodeOrder = "voice.episode_no IS NULL, voice.episode_no ASC, voice.id ASC"

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// applyVoiceType 挂上类型过滤。空串 = 不过滤 —— ⭐ 老调用方行为完全不变。
//
// ⛔ 值不做校验也不做映射: 它直接来自 proto 的字面量 (audio_drama / hanmai),
// 传一个不存在的值只会查出空集, 不会出错 —— 而那正是"传错了"该有的表现。
func applyVoiceType(q *gorm.DB, voiceType string) *gorm.DB {
	if voiceType == "" {
		return q
	}
	return q.Where("voice.voice_type = ?", voiceType)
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

// ListOrderBy 全部音声 —— ⭐ 系列聚合 + 组内按集号正序 (见 seriesGroupedOrder)。
//
// ⚠️ orderBy 入参【当前被忽略】: 契约上只有"最新入库在前"这一种, 而它现在的单位是系列。
// ⛔ 谁要加第二种排序, 请在 proto 里加枚举值并在这里分支, 不要悄悄改这一条的含义。
func (r *repository) ListOrderBy(ctx context.Context, _ OrderField, f ListFilter, offset, limit int) ([]*Voice, int64, error) {
	q := applyScope(applyVoiceType(r.selectVoice(ctx), f.VoiceType), f.Scope)
	if f.SinglesOnly {
		q = q.Where(singlesOnlyWhere)
	}
	if f.Author != "" {
		q = dimColumns[shared.DimAuthor].Where(q, f.Author)
	}
	q = shared.WhereHasAllTags(q, r.db, "voice_tags", "voice_id", "voice.id", f.TagIDs)
	return r.listAndCountGrouped(q, offset, limit)
}

// ListFilter 全部音声的可选过滤; 零值 = 不过滤, 各条件之间是 AND。
type ListFilter struct {
	VoiceType   string // audio_drama / hanmai
	SinglesOnly bool   // 只要不成系列的单篇
	Scope              // 出品方 / 季
	// Author 单个名字, 匹配同 ListByAuthor (作者串按「、」拆开后整名精确, dimColumns 的作者列)。
	Author string
	// TagIDs 同时含全部这些标签 (AND, 同 ListByTagIDs)。
	TagIDs []int64
}

// applyScope 挂上出品方 / 季过滤 (每集按自己的列)。零值 = 不加任何条件。⚠️ 调用前已 Validate。
func applyScope(q *gorm.DB, sc Scope) *gorm.DB {
	if sc.Studio != "" {
		q = q.Where("voice.studio = ?", sc.Studio)
	}
	if sc.NoStudio {
		q = q.Where("(voice.studio IS NULL OR voice.studio = '')")
	}
	if sc.Season != 0 {
		q = q.Where("voice.season = ?", sc.Season)
	}
	return q
}

// singlesOnlyWhere 不成系列的单篇: 没有系列名, 或它的系列 (出品方, 系列名) 只有这一集。
// ⭐ 「成系列 = 两集以上」与 ListSeries 的门槛是同一条 (seriesMinEpisodes), 两边互补、不重不漏。
var singlesOnlyWhere = "voice.series IS NULL OR voice.series = '' OR (" + studioKey + ", voice.series) IN " +
	"(SELECT " + seriesKeyInner + " FROM voice WHERE series IS NOT NULL AND series <> '' GROUP BY " + seriesKeyInner +
	" HAVING COUNT(*) < " + strconv.Itoa(seriesMinEpisodes) + ")"

// dimColumns 各维度落在哪一列、怎么匹配 —— ListBy<维度>、维度统计、维度页说明共用这一份。
//
// ⚠️ 列名带表名: 全部音声的列表连了一张按 series 分组的派生表 (seriesGroupJoin), 不带会有歧义。
// ⭐ 作者按「、」拆开后精确匹配: author 是多人拼接串 (「小烟、小琳」), 子串匹配会串到名字相近的人。
var dimColumns = map[shared.FacetDim]shared.DimColumn{
	shared.DimAuthor: {Column: "voice.author", Match: shared.MatchSepList, Sep: namelist.IdeographicComma, Person: true},
	shared.DimSeries: {Column: "voice.series", Match: shared.MatchExact},
}

// facetSource 维度统计的取数列: 音声没有封面、没有发行日, 只有计数。
var facetSource = shared.FacetSource{
	Table: "voice", CoverExpr: "''", YearExpr: "0", VolumeExpr: "0", MakerExpr: "''", OrderExpr: orderLatest,
	// 最近更新按入库日: 音声没有发行日。
	LatestExpr: shared.CreatedAtSiteDateSQL,
}

// summarySource 维度页说明的取数列: 一起合作的作者从 author 拆。
var summarySource = shared.SummarySource{
	Table: "voice", IDColumn: "voice.id", YearExpr: "0",
	MakerExpr: "''", CastExpr: "voice.author", CastSep: namelist.IdeographicComma,
	TagTable: "voice_tags", TagFK: "voice_id",
	// 说明的件数按类型拆开 (音声「集」、喊麦「首」各自配量词)。
	KindExpr: "voice.voice_type",
}

// ListBySeries 精确匹配 series, 按集号升序 —— 系列内是有先后的, ⛔ 不按入库时间。
//
// ⚠️ 精确而非 LIKE: 系列名是从文件名解析出来的完整串, 子串匹配会把
// 「女友的露出和调教」与「女友的露出和调教 第七部」混成一个系列。
// studio 非 nil 时再对上出品方 (小系列的身份); nil 只按名字 —— by-facet 的 series 维度要这个旧行为。
func (r *repository) ListBySeries(ctx context.Context, series string, studio *string, tagIDs []int64, offset, limit int) ([]*Voice, int64, error) {
	base := dimColumns[shared.DimSeries].Where(r.selectVoice(ctx), series)
	if studio != nil {
		base = base.Where(studioKey+" = ?", *studio)
	}
	base = shared.WhereHasAllTags(base, r.db, "voice_tags", "voice_id", "voice.id", tagIDs)
	return r.listAndCount(base, offset, limit, episodeOrder)
}

// ListByAuthor 这位作者参与的全部音声, 排序与全部音声相同 (系列聚合 + 组内集号正序)。
func (r *repository) ListByAuthor(ctx context.Context, author string, tagIDs []int64, offset, limit int) ([]*Voice, int64, error) {
	base := dimColumns[shared.DimAuthor].Where(r.selectVoice(ctx), author)
	base = shared.WhereHasAllTags(base, r.db, "voice_tags", "voice_id", "voice.id", tagIDs)
	return r.listAndCountGrouped(base, offset, limit)
}

// ListByAnyAuthor 作者串里含 names 任一位的音声, 不含 excludeID 与系列 exclude (出品方, 系列名) 的各集 (系列名空 = 只排除 excludeID);
// 排序同全部音声。匹配每个名字的方式与 ListByAuthor 同一个 (dimColumns 的作者列)。
// 总数按类型拆开给 (作者可能两个类型都有作品; 各项之和就是总数, 不另数一遍)。
func (r *repository) ListByAnyAuthor(ctx context.Context, names []string, excludeID int64, exclude SeriesKey, offset, limit int) ([]*Voice, TypeCounts, error) {
	base := dimColumns[shared.DimAuthor].WhereAny(r.selectVoice(ctx), names).Where("voice.id <> ?", excludeID)
	if exclude.Series != "" {
		base = base.Where("(voice.series IS NULL OR voice.series <> ? OR "+studioKey+" <> ?)", exclude.Series, exclude.Studio)
	}
	counts, err := countByType(base)
	if err != nil {
		return nil, nil, err
	}
	items, err := listGrouped(base, offset, limit)
	if err != nil {
		return nil, nil, err
	}
	return items, counts, nil
}

// countByType base 的件数按类型拆开 (一条 GROUP BY; 各项之和 = base 的 COUNT(*))。
func countByType(base *gorm.DB) (TypeCounts, error) {
	var rows []struct {
		VoiceType string `gorm:"column:voice_type"`
		N         int    `gorm:"column:n"`
	}
	if err := base.Session(&gorm.Session{}).
		Select("voice.voice_type AS voice_type, COUNT(*) AS n").
		Group("voice.voice_type").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := TypeCounts{}
	for _, x := range rows {
		out.add(x.VoiceType, x.N)
	}
	return out, nil
}

// SeriesEpisode 系列清单 / 随机播放用的一集 (窄行)。出品方 / 系列名 NULL 读成空串、季 / 集号 NULL 读成 0。
type SeriesEpisode struct {
	ID          int64  `gorm:"column:id"`
	Studio      string `gorm:"column:studio"`
	Season      int32  `gorm:"column:season"`
	Series      string `gorm:"column:series"`
	EpisodeNo   int32  `gorm:"column:episode_no"`
	Author      string `gorm:"column:author"`
	DurationSec int32  `gorm:"column:duration_sec"`
	VoiceType   string `gorm:"column:voice_type"`
	// CreatedAt created_at 原值 (datetime, UTC 墙上时间); NULL = nil。只在仓储层读, 换算成 CreatedUnix。
	CreatedAt *time.Time `gorm:"column:created_at"`
	// CreatedUnix 入库时刻 (Unix 秒, 按 gormdb.DatetimeUTC 解读 created_at); NULL 读成 0。随机播放的快照、目录的入库时刻用。
	CreatedUnix int64 `gorm:"-"`
}

// ListSeriesEpisodes 见接口注释。一条 SQL 读九个短列 (音声全表几百行), 分组在 service 里做。
func (r *repository) ListSeriesEpisodes(ctx context.Context) ([]SeriesEpisode, error) {
	return r.listEpisodeRows(ctx, true)
}

// ListEpisodes 见接口注释。
func (r *repository) ListEpisodes(ctx context.Context) ([]SeriesEpisode, error) {
	return r.listEpisodeRows(ctx, false)
}

// listEpisodeRows 窄行的唯一取法; seriesOnly 只要有系列名的。
// ⭐ 系列内的先后在这里由 episodeOrder 排定, 归组 (groupBySeries) 保持这个顺序 —— 与详情的「同一系列」同一份。
func (r *repository) listEpisodeRows(ctx context.Context, seriesOnly bool) ([]SeriesEpisode, error) {
	q := r.db.WithContext(ctx).
		Table("voice").
		Select("id, " + studioKey + " AS studio, COALESCE(season, 0) AS season, COALESCE(series, '') AS series, " +
			"COALESCE(episode_no, 0) AS episode_no, COALESCE(author, '') AS author, " +
			"COALESCE(duration_sec, 0) AS duration_sec, COALESCE(voice_type, '') AS voice_type, created_at")
	if seriesOnly {
		q = q.Where("series IS NOT NULL AND series <> ''")
	}
	var out []SeriesEpisode
	if err := q.Order(studioKey + " ASC, COALESCE(voice.series, '') ASC, " + episodeOrder).Find(&out).Error; err != nil {
		return nil, err
	}
	// ⚠️ 不用 SQL 的 UNIX_TIMESTAMP: 它按会话时区 (+09:00) 解读 UTC 墙上时间, 早 9 小时; 统一经 gormdb.DatetimeUTC。
	for i := range out {
		if t := out[i].CreatedAt; t != nil && !t.IsZero() {
			out[i].CreatedUnix = gormdb.DatetimeUTC(*t).Unix()
		}
	}
	return out, nil
}

// StudioSeasonCount 一个 (出品方, 季, 类型) 的作品数。出品方空串 = 没有出品方, 季 0 = 没有季。
// 同一 (出品方, 季) 跨类型时有多行 (计数要按类型拆开), 合并在 buildStudioList。
type StudioSeasonCount struct {
	Studio    string `gorm:"column:studio"`
	Season    int32  `gorm:"column:season"`
	VoiceType string `gorm:"column:voice_type"`
	Works     int    `gorm:"column:works"`
}

// ListStudioSeasonCounts 见接口注释。全表一次聚合 (几百行), 排序在 service 里做。
func (r *repository) ListStudioSeasonCounts(ctx context.Context) ([]StudioSeasonCount, error) {
	var out []StudioSeasonCount
	err := r.db.WithContext(ctx).
		Table("voice").
		Select(studioKey + " AS studio, COALESCE(voice.season, 0) AS season, voice.voice_type AS voice_type, COUNT(*) AS works").
		Group(studioKey + ", COALESCE(voice.season, 0), voice.voice_type").
		Scan(&out).Error
	return out, err
}

// ListFacetWorks 见接口注释。不支持的维度返回 shared.ErrDimUnsupported。
func (r *repository) ListFacetWorks(ctx context.Context, dim shared.FacetDim, voiceType string) ([]shared.FacetWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListFacetWorks(ctx, r.db, facetSource, col, func(q *gorm.DB) *gorm.DB { return applyVoiceType(q, voiceType) })
}

// ListSummaryWorks 见接口注释。
func (r *repository) ListSummaryWorks(ctx context.Context, dim shared.FacetDim, value string) ([]shared.SummaryWork, error) {
	col, err := shared.DimColumnOf(dimColumns, dim)
	if err != nil {
		return nil, err
	}
	return shared.ListSummaryWorks(ctx, r.db, summarySource, col, value)
}

// TagCountsOfIDs 见接口注释。
func (r *repository) TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]shared.TagCount, error) {
	return shared.TagCountsOfIDs(ctx, r.db, summarySource.TagTable, summarySource.TagFK, ids, exclude, limit)
}

// ListSummaryWorksByTags 见接口注释。
func (r *repository) ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]shared.SummaryWork, error) {
	return shared.ListSummaryWorksByTags(ctx, r.db, summarySource, tagIDs)
}

// SearchByKeyword title / author / description 三列 LIKE。
func (r *repository) SearchByKeyword(ctx context.Context, keyword string, offset, limit int) ([]*Voice, int64, error) {
	p := shared.LikeContains(keyword)
	base := r.selectVoice(ctx).Where("title LIKE ? OR author LIKE ? OR description LIKE ?", p, p, p)
	return r.listAndCount(base, offset, limit, orderLatest)
}

// ListByTagIDs AND 语义: 同时含全部 tag。空列表 = 全部 (与其余资源一致)。
func (r *repository) ListByTagIDs(ctx context.Context, tagIDs []int64, voiceType string, offset, limit int) ([]*Voice, int64, error) {
	base := applyVoiceType(r.selectVoice(ctx), voiceType)
	if len(tagIDs) > 0 {
		sub := r.db.Table("voice_tags").
			Select("voice_id").
			Where("tag_id IN ?", tagIDs).
			Group("voice_id").
			Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))
		base = base.Where("id IN (?)", sub)
	}
	// ⭐ 与"全部音声"同一排序 —— 同一个列表换个筛选条件就换一种顺序会很怪
	// (用户 2026-09-16 选了两处一致)。
	return r.listAndCountGrouped(base, offset, limit)
}

func (r *repository) ListTagIDsByVoiceID(ctx context.Context, voiceID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Table("voice_tags").
		Where("voice_id = ?", voiceID).
		Order("tag_id").
		Pluck("tag_id", &ids).Error
	return ids, err
}

// ListUsedTagCounts 在用标签 + 作品数。
//
// ⚠️ 不带过滤时仍走 shared 的通用实现 (七个类型共用那一份, ⛔ 不重复一遍);
// 带过滤时必须自己写 —— 那个 helper 只接受表名, 表达不了"先按类型筛主表再聚合"。
//
// ⭐ 排序与通用实现保持一致 (count DESC, tag_id ASC): 第二键是稳定性用的,
// 否则同数标签每次顺序可能不同, 客户端"取前 N"会跟着抖。
func (r *repository) ListUsedTagCounts(ctx context.Context, voiceType string, limit int) ([]shared.TagCount, error) {
	if voiceType == "" {
		return shared.ListUsedTagCounts(ctx, r.db, "voice_tags", limit)
	}
	q := r.db.WithContext(ctx).
		Table("voice_tags").
		Select("voice_tags.tag_id AS tag_id, COUNT(*) AS n").
		Joins("JOIN voice ON voice.id = voice_tags.voice_id").
		Where("voice.voice_type = ?", voiceType).
		Group("voice_tags.tag_id").
		Order("n DESC, tag_id ASC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	var out []shared.TagCount
	if err := q.Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// listAndCountGrouped 系列聚合排序的分页模板。
//
// ⚠️ Count 用【不带 JOIN】的 base: 派生表按 series 分组, 每行最多匹配一行, 不会放大计数;
// 但挂上去等于每次计数都白跑一次聚合。
func (r *repository) listAndCountGrouped(base *gorm.DB, offset, limit int) ([]*Voice, int64, error) {
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items, err := listGrouped(base, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// listGrouped 一页 (系列聚合的顺序, 见 listAndCountGrouped)。
func listGrouped(base *gorm.DB, offset, limit int) ([]*Voice, error) {
	var items []*Voice
	err := base.Session(&gorm.Session{}).
		Joins(seriesGroupJoin).
		Order(seriesGroupedOrder).
		Offset(offset).
		Limit(limit).
		Find(&items).Error
	return items, err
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

// ListTagPairs 见接口注释。
func (r *repository) ListTagPairs(ctx context.Context, voiceType string) ([]TagPair, error) {
	var out []TagPair
	err := r.db.WithContext(ctx).
		Table("voice_tags").
		Select("voice_tags.voice_id AS voice_id, voice_tags.tag_id AS tag_id").
		Joins("JOIN voice ON voice.id = voice_tags.voice_id").
		Where("voice.voice_type = ?", voiceType).
		Order("voice_tags.voice_id ASC, voice_tags.tag_id ASC").
		Find(&out).Error
	return out, err
}
