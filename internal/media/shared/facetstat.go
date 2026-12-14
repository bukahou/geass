package shared

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/namelist"
)

// FacetDim 维度。与契约 facet.v1.Dim 一一对应 (翻译在 facetproto.go), 各类型的仓储用它查自己的列描述。
type FacetDim int

const (
	DimActress FacetDim = iota + 1
	DimActor
	DimMaker
	DimStudio
	DimSeries
	DimAuthor
	// DimTag 题材: 不落在某一列, 作品集合 = 同时含全部这些标签 (与 ListByTags 同一条件, 见 WhereHasAllTags)。
	// 只有维度页说明用它 (FacetSummaryOf); 维度取值统计 (排名) 不支持 —— 题材的排名是 /tags。
	DimTag
	// ⚠️ 以下只能往后加: 值会进缓存 key (各仓储的 facet_works), 插在中间会让已缓存的素材对错维度。
	DimDirector
	DimCountry
	DimLabel
)

// MatchMode 维度值怎么匹配。
//
// ⭐ 这是 ListBy<维度>、维度页说明、组合筛选共用的【唯一】匹配规则 —— 列表与说明各写一个 WHERE 时,
// 说明里的「48 部」与点进去的列表迟早对不上。
type MatchMode int

const (
	// MatchExact col = ? (系列名 / 工作室这类完整串)。
	MatchExact MatchMode = iota
	// MatchContains col LIKE '%v%' (沿用 av 主演 / 厂牌、里番系列 / 制作的既有口径)。
	MatchContains
	// MatchCommaSet 逗号多值列里有一项精确等于它 (clip 出演、movie 导演 / 演员 / 国家)。
	// 逗号两侧与整串两端的空白不计 —— 计数按 namelist.Split 拆 (去两侧空白), 匹配必须同样不计,
	// 否则「A, B」里的 B 有计数却查不到。
	MatchCommaSet
	// MatchSepList 按 Sep 拆开后精确等于某一项 (voice 作者, 分隔符是「、」, FIND_IN_SET 用不上)。
	MatchSepList
	// MatchExactBinary 按字节精确相等 (区分大小写)。列的排序规则不分大小写时, MatchExact 会把只差大小写的
	// 两个取值当成同一个, 而计数按原串分组 —— 两边的「相等」不同, 排名上的部数就不等于列表总数。
	MatchExactBinary
)

// DimColumn 一个维度落在哪一列、怎么匹配、多值时怎么拆。
//
// ⛔ Column 会拼进 SQL (列名不能走绑定参数), 只能由各仓储用常量给出。
type DimColumn struct {
	Column string
	Match  MatchMode
	// Sep 多值列的分隔符; 空串 = 单值列。
	Sep string
	// Person 人名维度: 维度页说明给「一起出演过的人」。
	Person bool
}

// Where 加上「这一列匹配 value」的条件。
func (c DimColumn) Where(q *gorm.DB, value string) *gorm.DB {
	switch c.Match {
	case MatchContains:
		return q.Where(c.Column+" LIKE ?", LikeContains(value))
	case MatchCommaSet:
		return q.Where("FIND_IN_SET(?, "+commaSetNormalized(c.Column)+")", value)
	case MatchSepList:
		// 两端补上分隔符后找「分隔符 + 名字 + 分隔符」, 只命中完整的一项。
		return q.Where("CONCAT(?, "+c.Column+", ?) LIKE ?", c.Sep, c.Sep, "%"+c.Sep+likeEscaper.Replace(value)+c.Sep+"%")
	case MatchExactBinary:
		// 前半走列上的索引 (按列的排序规则), 后半按字节再筛一次。
		return q.Where(c.Column+" = ? AND "+c.Column+" COLLATE utf8mb4_bin = ?", value, value)
	default:
		return q.Where(c.Column+" = ?", value)
	}
}

// commaSetNormalized 去掉逗号两侧与整串两端的空白后的列表达式 (FIND_IN_SET 按原样逐项比较, 不去空白)。
// [[:space:]] 只认 ASCII 空白; 全角空格不在其中 (namelist.Split 会去掉它) —— 库里目前没有这种写法。
func commaSetNormalized(column string) string {
	return "REGEXP_REPLACE(REGEXP_REPLACE(" + column + ", '^[[:space:]]+|[[:space:]]+$', ''), '[[:space:]]*,[[:space:]]*', ',')"
}

// WhereAny 加上「这一列匹配 values 里任一个」的条件 (每个值的匹配方式同 Where, 之间是 OR, 整体加括号)。
// values 为空时加一个永假条件 (没有可匹配的名字 = 一部都不算), ⛔ 不是不加条件。
func (c DimColumn) WhereAny(q *gorm.DB, values []string) *gorm.DB {
	if len(values) == 0 {
		return q.Where("1 = 0")
	}
	fresh := func() *gorm.DB { return q.Session(&gorm.Session{NewDB: true}) }
	group := c.Where(fresh(), values[0])
	for _, v := range values[1:] {
		group = group.Or(c.Where(fresh(), v))
	}
	return q.Where(group)
}

// Values 一部作品在这一列上的取值: 多值列按 Sep 拆开 (namelist.Split), 单值列是去两侧空白的整串。
func (c DimColumn) Values(raw string) []string {
	if c.Sep != "" {
		return namelist.Split(raw, c.Sep)
	}
	if v := strings.TrimSpace(raw); v != "" {
		return []string{v}
	}
	return nil
}

// WhereHasAllTags 加「同时含全部这些标签」(AND) 的条件; ids 为空时原样返回。重复的 id 只算一次
// (按「命中的不同标签数 = 给的个数」判 AND, 不去重的话重复的 id 会让每部作品都凑不够数)。
//
// ⛔ joinTable / fk 会拼进 SQL, 只能是常量。主表的主键列名按 idColumn 给 (连表查询时要带表名)。
func WhereHasAllTags(q, db *gorm.DB, joinTable, fk, idColumn string, ids []int64) *gorm.DB {
	ids = dedupeIDs(ids)
	if len(ids) == 0 {
		return q
	}
	sub := db.Table(joinTable).
		Select(fk).
		Where("tag_id IN ?", ids).
		Group(fk).
		Having("COUNT(DISTINCT tag_id) = ?", len(ids))
	return q.Where(idColumn+" IN (?)", sub)
}

// ===== 维度取值统计 (排名带配图) =====

// FacetSource 一张表取统计素材时各项用哪一列。⛔ 全部拼进 SQL, 只能是常量。
type FacetSource struct {
	Table string
	// CoverExpr 封面相对路径的列 (没有封面的类型写 "''")。
	CoverExpr string
	// YearExpr 发行年 (没有可靠发行日的类型写 "0")。
	YearExpr string
	// VolumeExpr 卷号 (没有卷号的类型写 "0")。
	VolumeExpr string
	// MakerExpr 系列统计里「制作 / 工作室」取哪一列 (没有写 "''")。
	MakerExpr string
	// OrderExpr 新的在前的全序, 如 "release_date DESC, id DESC"。配图取排在最前且有封面的那部。
	OrderExpr string
	// LatestExpr 「最近更新」顺序用的日期 (SQL 表达式, 取 DATE() 后按日比较): 发布日靠得住的类型用发布日列 (date 类型,
	// 本身就是 JST 日期), 发布日不可靠或没有的用入库日 —— 写 CreatedAtSiteDateSQL (created_at 存的是 UTC 墙上时间,
	// 要换成 JST 再取日, 与卡片 addedAt 按 JST 显示的日期一致)。⛔ 不写裸的 "created_at": DATE() 之后是 UTC 日期。
	LatestExpr string
}

// FacetWork 统计用的一部作品 (窄行)。Cover 在仓储层是相对路径。
type FacetWork struct {
	ID     int64  `gorm:"column:id"`
	Raw    string `gorm:"column:raw"`
	Cover  string `gorm:"column:cover"`
	Year   int    `gorm:"column:y"`
	Volume int32  `gorm:"column:vol"`
	Maker  string `gorm:"column:mk"`
	// Latest 这部的 LatestExpr 的日期 (JST 当天 00:00); nil = 没有这个日期。
	Latest *time.Time `gorm:"column:latest"`
}

// FacetWorksCacheMethod 维度统计素材 (FacetWork 列表) 在查询缓存里的方法名, 六个类型的缓存装饰器共用。
// ⚠️ FacetWork 加列、或某列的取法变了 (如 Latest 改成按 JST 取日) 时要换这个名字: 缓存值是 JSON, 旧形状 / 旧取法的值
// 照样解得开, 不换名的话上线后要等 TTL 过期, 期间读到的是旧值。
const FacetWorksCacheMethod = "facet_works_v3"

// ListFacetWorks 取这一列有值的全部作品的窄行, 按 src.OrderExpr 排好 (新的在前)。
//
// ⭐ 一条 SQL, 只读六个短列; 私密各表都在千行以内, 拆分、计数、挑图在 Go 里做 (AggregateFacetStats)。
// ⛔ 不按取值逐个回库 (N+1)。多值列 (逗号 / 顿号拼接) 在 SQL 里也拆不干净。
// scopes 是类型自己的附加条件 (如音声只数某一类), 原样挂在这条 SQL 上; 不给 = 不加。
func ListFacetWorks(ctx context.Context, db *gorm.DB, src FacetSource, col DimColumn, scopes ...func(*gorm.DB) *gorm.DB) ([]FacetWork, error) {
	var out []FacetWork
	err := db.WithContext(ctx).
		Table(src.Table).
		Select("id, " + col.Column + " AS raw, COALESCE(" + src.CoverExpr + ", '') AS cover, " +
			"COALESCE(" + src.YearExpr + ", 0) AS y, COALESCE(" + src.VolumeExpr + ", 0) AS vol, " +
			"COALESCE(" + src.MakerExpr + ", '') AS mk, DATE(" + src.LatestExpr + ") AS latest").
		Where(col.Column + " IS NOT NULL AND " + col.Column + " <> ''").
		Scopes(scopes...).
		Order(src.OrderExpr).
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FacetStat 维度的一个取值。Image / Images 在 AggregateFacetStats 出来时是相对路径,
// service 经 FacetStatImagesToURLs 拼成完整 URL。
type FacetStat struct {
	Value     string
	Count     int
	Image     string
	Images    []string
	Maker     string
	FirstYear int
	LastYear  int
	// Latest 与 Count 同一批作品里最新的 LatestExpr 日期; nil = 这些作品都没有。
	Latest *time.Time
}

// FacetOrder 维度取值统计的顺序 (与契约 facet.v1.FacetOrder 一一对应, 翻译在 facetproto.go)。
type FacetOrder int

const (
	// FacetOrderCount 部数从多到少: count DESC, value ASC。
	FacetOrderCount FacetOrder = iota
	// FacetOrderLatest 最近更新: Latest DESC (没有日期的排最后), 同日 count DESC, 再 value ASC。
	FacetOrderLatest
)

// facetStatBefore a 是否排在 b 前面 —— 两种顺序都是全序 (最后一键 value 不会相同), 两次请求顺序一致。
func facetStatBefore(order FacetOrder, a, b FacetStat) bool {
	if order == FacetOrderLatest {
		switch {
		case a.Latest == nil && b.Latest != nil:
			return false
		case a.Latest != nil && b.Latest == nil:
			return true
		case a.Latest != nil && !a.Latest.Equal(*b.Latest):
			return a.Latest.After(*b.Latest)
		}
	}
	if a.Count != b.Count {
		return a.Count > b.Count
	}
	return a.Value < b.Value
}

// seriesImageMax 系列项带前几卷的封面 (客户端叠成一叠)。
const seriesImageMax = 3

// AggregateFacetStats 按取值计数并挑图。works 须是 ListFacetWorks 的顺序 (新的在前)。
//
// 规则:
//   - 计数: 多值列拆开后每人各记一部, 单值列按整串 (DimColumn.Values)。
//   - 配图: 最新一部有封面的那部的封面 (新的在前, 第一个有封面的)。
//   - 年份跨度: 这些作品里已知发行年的最小 / 最大值。
//   - 最新日期 (Latest): 这些作品里最晚的 LatestExpr 日期 —— 与计数同一批作品 (同一次拆分)。
//   - 系列 (series=true) 另给: 卷号正序 (无卷号的排后、同卷号 id 正序) 的前三卷封面, 与最新一部的制作。
//   - keyword 非空时只留取值包含它的 (不分大小写)。
//   - 顺序按 order (见 FacetOrder) —— 全序, 两次请求顺序一致; limit <= 0 = 全部。
func AggregateFacetStats(works []FacetWork, col DimColumn, series bool, keyword string, limit int, order FacetOrder) []FacetStat {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	type agg struct {
		stat    FacetStat
		members []FacetWork
	}
	index := map[string]*agg{}
	var firstSeen []*agg // 按第一次出现的顺序, 排序前的稳定底序
	for _, w := range works {
		for _, v := range col.Values(w.Raw) {
			if kw != "" && !strings.Contains(strings.ToLower(v), kw) {
				continue
			}
			a, ok := index[v]
			if !ok {
				a = &agg{stat: FacetStat{Value: v}}
				index[v] = a
				firstSeen = append(firstSeen, a)
			}
			s := &a.stat
			s.Count++
			if s.Image == "" && w.Cover != "" {
				s.Image = w.Cover
			}
			if s.Maker == "" && w.Maker != "" {
				s.Maker = w.Maker
			}
			if w.Year > 0 {
				if s.FirstYear == 0 || w.Year < s.FirstYear {
					s.FirstYear = w.Year
				}
				if w.Year > s.LastYear {
					s.LastYear = w.Year
				}
			}
			if w.Latest != nil && (s.Latest == nil || w.Latest.After(*s.Latest)) {
				s.Latest = w.Latest
			}
			if series {
				a.members = append(a.members, w)
			}
		}
	}
	out := make([]FacetStat, 0, len(firstSeen))
	for _, a := range firstSeen {
		s := a.stat
		if series {
			s.Images = firstVolumeCovers(a.members, seriesImageMax)
		} else {
			s.Maker = ""
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return facetStatBefore(order, out[i], out[j]) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// firstVolumeCovers 卷号正序的前 n 卷封面 (没有封面的跳过)。无卷号 (0) 的排在有卷号的后面, 同卷号按 id 正序。
func firstVolumeCovers(members []FacetWork, n int) []string {
	sorted := append([]FacetWork(nil), members...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if (a.Volume == 0) != (b.Volume == 0) {
			return b.Volume == 0
		}
		if a.Volume != b.Volume {
			return a.Volume < b.Volume
		}
		return a.ID < b.ID
	})
	var out []string
	for _, w := range sorted {
		if w.Cover == "" {
			continue
		}
		out = append(out, w.Cover)
		if len(out) == n {
			break
		}
	}
	return out
}

// FacetStatImagesToURLs 把配图相对路径原地拼成完整 URL 并返回 stats (空路径保持空串)。
func FacetStatImagesToURLs(stats []FacetStat, b *URLBuilder) []FacetStat {
	for i := range stats {
		stats[i].Image = b.BuildCoverURL(stats[i].Image)
		for j := range stats[i].Images {
			stats[i].Images[j] = b.BuildCoverURL(stats[i].Images[j])
		}
	}
	return stats
}

// ===== 维度取值的说明 (维度页头部) =====

// SummarySource 维度页说明取哪几列。⛔ 全部拼进 SQL, 只能是常量。
type SummarySource struct {
	Table string
	// IDColumn 主键列 (连表的表要带表名)。
	IDColumn string
	// YearExpr 发行年 (发行日不可靠或没有的类型写 "0", 说明里就不给年份跨度)。
	YearExpr string
	// MakerExpr 厂牌 / 制作 / 工作室 (没有写 "''")。
	MakerExpr string
	// CastExpr 人名列 (没有写 "''"), 按 CastSep 拆。
	CastExpr string
	CastSep  string
	// TagTable / TagFK 标签关联表与它指向主表的外键列 (题材维度的作品集合与「这些作品里的题材」都用它)。
	TagTable string
	TagFK    string
	// KindExpr 子库 (分子库的类型才写, 如 voice 的 voice_type; 空 = 不分子库, 说明里不给 KindCounts)。
	KindExpr string
}

// kindSelect 子库列的取法; 不分子库时恒为空串。
func (src SummarySource) kindSelect() string {
	if src.KindExpr == "" {
		return "''"
	}
	return "COALESCE(" + src.KindExpr + ", '')"
}

// summarySelect 说明窄行的列 (两种作品集合共用一份)。
func (src SummarySource) summarySelect() string {
	return src.IDColumn + " AS id, COALESCE(" + src.YearExpr + ", 0) AS y, " +
		"COALESCE(" + src.MakerExpr + ", '') AS mk, COALESCE(" + src.CastExpr + ", '') AS cast, " +
		src.kindSelect() + " AS kind"
}

// SummaryWork 说明用的一部作品 (窄行)。
type SummaryWork struct {
	ID    int64  `gorm:"column:id"`
	Year  int    `gorm:"column:y"`
	Maker string `gorm:"column:mk"`
	Cast  string `gorm:"column:cast"`
	Kind  string `gorm:"column:kind"`
}

// ListSummaryWorks 取匹配 value 的全部作品的窄行 —— 匹配条件就是 ListBy<维度> 的那一个 (DimColumn.Where)。
func ListSummaryWorks(ctx context.Context, db *gorm.DB, src SummarySource, col DimColumn, value string) ([]SummaryWork, error) {
	q := db.WithContext(ctx).Table(src.Table).Select(src.summarySelect())
	var out []SummaryWork
	if err := col.Where(q, value).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListSummaryWorksByTags 题材维度的作品集合: 同时含全部 tagIDs 的作品的窄行 —— 条件就是 ListByTags 的那一个 (WhereHasAllTags)。
func ListSummaryWorksByTags(ctx context.Context, db *gorm.DB, src SummarySource, tagIDs []int64) ([]SummaryWork, error) {
	q := db.WithContext(ctx).Table(src.Table).Select(src.summarySelect())
	var out []SummaryWork
	if err := WhereHasAllTags(q, db, src.TagTable, src.TagFK, src.IDColumn, tagIDs).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// NameCount 一个名字与作品数。
type NameCount struct {
	Name  string
	Count int
}

// FacetSummary 维度取值的说明。Tags 由调用方另取 (TagCountsOfIDs) 后填入。
type FacetSummary struct {
	Count     int
	FirstYear int
	LastYear  int
	TopMakers []NameCount
	CoStars   []NameCount
	Tags      []TagCount
	// KindCounts Count 按子库拆开 (Name = 子库; 只列有的, 按 Name 升序), 各项之和 = Count。不分子库时为空。
	KindCounts []NameCount
}

// 说明里各列表的上限。
const (
	summaryMakerMax  = 2
	summaryCoStarMax = 8
	// SummaryTagMax 说明里的标签上限 (调用方取标签时用)。
	SummaryTagMax = 12
)

// Summarize 由作品窄行算出说明 (纯函数)。
//
//   - withMakers: 维度本身是厂牌 / 工作室时传 false (「常在的厂牌」就是它自己, 不给)。
//   - 人名维度 (col.Person) 给一起出演过的人: 拆 Cast 后去掉 self, 每人记部数。
//   - 两个名单的顺序都是 (count DESC, name ASC)。
func Summarize(works []SummaryWork, col DimColumn, castSep, self string, withMakers bool) FacetSummary {
	s := FacetSummary{Count: len(works)}
	makers := map[string]int{}
	cast := map[string]int{}
	kinds := map[string]int{}
	for _, w := range works {
		if w.Kind != "" {
			kinds[w.Kind]++
		}
		if w.Year > 0 {
			if s.FirstYear == 0 || w.Year < s.FirstYear {
				s.FirstYear = w.Year
			}
			if w.Year > s.LastYear {
				s.LastYear = w.Year
			}
		}
		if m := strings.TrimSpace(w.Maker); withMakers && m != "" {
			makers[m]++
		}
		if col.Person && castSep != "" {
			for _, name := range namelist.Split(w.Cast, castSep) {
				if name != self {
					cast[name]++
				}
			}
		}
	}
	s.TopMakers = topNames(makers, summaryMakerMax)
	s.CoStars = topNames(cast, summaryCoStarMax)
	s.KindCounts = kindCountsOf(kinds)
	return s
}

// kindCountsOf 各子库的件数, 按子库名升序 (顺序固定, 怎么排给人看由网关定); 没有时 nil。
func kindCountsOf(counts map[string]int) []NameCount {
	if len(counts) == 0 {
		return nil
	}
	out := make([]NameCount, 0, len(counts))
	for name, c := range counts {
		out = append(out, NameCount{Name: name, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func topNames(counts map[string]int, n int) []NameCount {
	out := make([]NameCount, 0, len(counts))
	for name, c := range counts {
		out = append(out, NameCount{Name: name, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// TagCountsOfIDs 这些作品身上的标签与作品数, (count DESC, tag_id ASC), 最多 limit 个; exclude 里的标签不计
// (题材维度的说明: 「这些作品里的【其它】题材」, 维度本身那几个每部都有, 列出来没有信息)。
// ⛔ joinTable / fk 会拼进 SQL, 只能是常量 (各仓储取自自己的 SummarySource)。
func TagCountsOfIDs(ctx context.Context, db *gorm.DB, joinTable, fk string, ids, exclude []int64, limit int) ([]TagCount, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []TagCount
	q := db.WithContext(ctx).
		Table(joinTable).
		Select("tag_id, COUNT(*) AS n").
		Where(fk+" IN ?", ids)
	if len(exclude) > 0 {
		q = q.Where("tag_id NOT IN ?", exclude)
	}
	err := q.
		Group("tag_id").
		Order("n DESC, tag_id ASC").
		Limit(limit).
		Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SummaryWorkIDs 取作品 id (给 TagCountsOfIDs)。
func SummaryWorkIDs(works []SummaryWork) []int64 {
	ids := make([]int64, 0, len(works))
	for _, w := range works {
		ids = append(ids, w.ID)
	}
	return ids
}

// ErrDimUnsupported 这个类型没有这个维度 (api 层映射成 InvalidArgument)。
var ErrDimUnsupported = errors.New("不支持的维度")

// ErrTagIDsRequired 题材维度没带标签 id (api 层映射成 InvalidArgument)。
var ErrTagIDsRequired = errors.New("题材维度需要至少一个标签 id")

// DimColumnOf 从各类型的维度表里取列描述; 表里没有 → ErrDimUnsupported。
func DimColumnOf(table map[FacetDim]DimColumn, dim FacetDim) (DimColumn, error) {
	c, ok := table[dim]
	if !ok {
		return DimColumn{}, ErrDimUnsupported
	}
	return c, nil
}

// FirstNonEmpty 返回第一个非空串; 都空返回空串。
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
