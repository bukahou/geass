package admin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/errgroup"

	"github.com/bukahou/geass/internal/mediaurl"
)

const (
	workPageSize     = 20
	workWatchLimit   = 6   // 侧板「谁看过」最多几条
	keywordMaxLength = 100 // 搜索词最多几个字; 随 ConsoleShell 下发, 前端不另写
)

// ErrWorkNotFound 作品不在片库。
var ErrWorkNotFound = errors.New("片库里没有这部作品")

// invalidQueryError 请求里的条件不成立; 文案直接给用户看。
type invalidQueryError string

func (e invalidQueryError) Error() string { return string(e) }

// WorkService 作品、标签两页的取数与口径。
type WorkService struct {
	repo       *Repository
	cdnBaseURL string
	now        func() time.Time
}

// NewWorkService 构造; mediaCDNBaseURL 用来把相对封面路径拼成完整地址。
func NewWorkService(repo *Repository, mediaCDNBaseURL string) *WorkService {
	return &WorkService{repo: repo, cdnBaseURL: mediaCDNBaseURL, now: time.Now}
}

// WorkQuery 作品页的一次请求。
type WorkQuery struct {
	// ScopeTypes 在这些类型里找; MediaType 不为空时只看这一类 (须在 ScopeTypes 里)
	ScopeTypes []string
	MediaType  string
	Filter     WorkFilter
	Sort       WorkSort
	Page       int32
}

// Work 作品列表的一行, 可以直接显示。
type Work struct {
	WorkRow
	Subtitle string
	CoverURL string
	Missing  []metadataField
	// ViewerCount 为 nil = 这一类不记播放历史 (不是 0 人看过)
	ViewerCount *int64
}

// WorkPage 作品页的一页。
type WorkPage struct {
	GeneratedAt time.Time
	Works       []Work
	Total       int64
	PageCount   int32
	TypeCounts  []TypeCount
	Tag         *TagRow
	// Unrecorded 按「有没有人看过」筛时没有参与的类型
	Unrecorded []string
}

// WorksTotal 全部作品数。
func (s *WorkService) WorksTotal(ctx context.Context) (int64, error) {
	counts, err := s.repo.CountWorks(ctx, mediaTables, "", WorkFilter{})
	if err != nil {
		return 0, err
	}
	var total int64
	for _, c := range counts {
		total += c.Total
	}
	return total, nil
}

// resolvedQuery 核对过的条件: scope = 范围里的全部类型, selected = 真正要列的类型, tag = 按哪个标签筛。
type resolvedQuery struct {
	scope, selected []mediaTable
	filter          WorkFilter
	tag             *TagRow
}

func (s *WorkService) resolveQuery(ctx context.Context, q WorkQuery) (resolvedQuery, error) {
	out := resolvedQuery{filter: q.Filter}
	var err error
	if out.scope, out.selected, err = resolveWorkTypes(q.ScopeTypes, q.MediaType); err != nil {
		return resolvedQuery{}, err
	}
	if q.Filter.Missing != "" && q.Filter.MissingAny {
		return resolvedQuery{}, invalidQueryError("「缺某一项」与「缺任意一项」只能选一个")
	}
	out.filter.Keyword = strings.TrimSpace(q.Filter.Keyword)
	if utf8.RuneCountInString(out.filter.Keyword) > keywordMaxLength {
		return resolvedQuery{}, invalidQueryError(fmt.Sprintf("搜索词太长, 最多 %d 个字", keywordMaxLength))
	}
	if q.Filter.TagID != 0 {
		if out.tag, err = s.findTag(ctx, q.MediaType, q.Filter.TagID); err != nil {
			return resolvedQuery{}, err
		}
	}
	return out, nil
}

// Selection 符合条件的全部作品, 与作品页一页页翻过去的次序相同 (Page 不看)。
func (s *WorkService) Selection(ctx context.Context, q WorkQuery) ([]workRef, error) {
	r, err := s.resolveQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListWorks(ctx, r.selected, r.filter, q.Sort, math.MaxInt32, 0)
	if err != nil {
		return nil, err
	}
	out := make([]workRef, len(rows))
	for i, row := range rows {
		out[i] = workRef{MediaType: row.MediaType, ID: row.ID}
	}
	return out, nil
}

// ListWorks 作品页。条件不成立报 invalidQueryError; 页码超过最后一页时 Works 为空。
func (s *WorkService) ListWorks(ctx context.Context, q WorkQuery) (WorkPage, error) {
	r, err := s.resolveQuery(ctx, q)
	if err != nil {
		return WorkPage{}, err
	}
	if q.Page < 1 {
		return WorkPage{}, invalidQueryError("页码从 1 开始")
	}
	out := WorkPage{GeneratedAt: s.now(), Tag: r.tag}
	var (
		rows   []WorkRow
		counts []WorkTypeCount
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		rows, err = s.repo.ListWorks(gctx, r.selected, r.filter, q.Sort, workPageSize, (int(q.Page)-1)*workPageSize)
		return err
	})
	g.Go(func() (err error) {
		counts, err = s.repo.CountWorks(gctx, r.scope, q.MediaType, r.filter)
		return err
	})
	if err := g.Wait(); err != nil {
		return WorkPage{}, err
	}
	for _, c := range counts {
		out.Total += c.Matched
		out.TypeCounts = append(out.TypeCounts, TypeCount{MediaType: c.MediaType, Count: c.Total})
	}
	out.PageCount = int32(max(1, (out.Total+workPageSize-1)/workPageSize))
	for _, row := range rows {
		out.Works = append(out.Works, s.toWork(row))
	}
	if q.Filter.Watched != nil {
		for _, t := range r.selected {
			if !t.InHistory {
				out.Unrecorded = append(out.Unrecorded, t.Type)
			}
		}
	}
	return out, nil
}

// resolveWorkTypes scope = 范围里的全部类型 (计数用), selected = 真正要列的类型。都按注册表顺序。
func resolveWorkTypes(scopeTypes []string, only string) (scope, selected []mediaTable, err error) {
	if len(scopeTypes) == 0 {
		return nil, nil, invalidQueryError("没有指定要看哪些类型")
	}
	wanted := map[string]bool{}
	for _, name := range scopeTypes {
		if _, err := lookupMediaTable(name); err != nil {
			return nil, nil, invalidQueryError("不认识的类型: " + name)
		}
		wanted[name] = true
	}
	for _, t := range mediaTables {
		if !wanted[t.Type] {
			continue
		}
		scope = append(scope, t)
		if only == "" || only == t.Type {
			selected = append(selected, t)
		}
	}
	if len(selected) == 0 {
		return nil, nil, invalidQueryError("这个类型不在所选的范围里")
	}
	return scope, selected, nil
}

// findTag 标签必须在这一类的标签库里: 标签编号跨类唯一, 拿别的类的编号来筛只会得到空表, 看不出是条件写错了。
func (s *WorkService) findTag(ctx context.Context, mediaType string, id int64) (*TagRow, error) {
	if mediaType == "" {
		return nil, invalidQueryError("按标签筛要同时选一个类型")
	}
	t, err := lookupMediaTable(mediaType)
	if err != nil {
		return nil, invalidQueryError("不认识的类型: " + mediaType)
	}
	tag, err := s.repo.FindTag(ctx, t, id)
	if err != nil {
		return nil, err
	}
	if tag == nil {
		return nil, invalidQueryError("这一类的标签库里没有这个标签")
	}
	return tag, nil
}

// worksByRef 点名的作品在列表里的那一行; 不在片库的没有。
func (s *WorkService) worksByRef(ctx context.Context, refs []workRef) (map[workRef]Work, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	rows, err := s.repo.ListWorks(ctx, mediaTables, WorkFilter{Only: idsByType(refs)}, sortAddedAt, len(refs), 0)
	if err != nil {
		return nil, err
	}
	out := make(map[workRef]Work, len(rows))
	for _, row := range rows {
		out[workRef{MediaType: row.MediaType, ID: row.ID}] = s.toWork(row)
	}
	return out, nil
}

func (s *WorkService) toWork(row WorkRow) Work {
	out := Work{WorkRow: row, Subtitle: row.subtitle(), CoverURL: mediaurl.BuildCoverURL(s.cdnBaseURL, row.CoverPath), Missing: row.missing()}
	if t, err := lookupMediaTable(row.MediaType); err == nil && t.InHistory {
		out.ViewerCount = &row.Viewers
	}
	return out
}

// subtitle 「番号 · 人或公司 · 年份 · 12 集」, 有哪项写哪项; 只有一集 / 一首时不写。
func (w WorkRow) subtitle() string {
	var parts []string
	for _, text := range []string{w.Code, w.Byline} {
		if text != "" {
			parts = append(parts, text)
		}
	}
	if w.ReleaseYear != nil {
		parts = append(parts, fmt.Sprint(*w.ReleaseYear))
	}
	if w.ItemCount > 1 {
		parts = append(parts, fmt.Sprintf("%d %s", w.ItemCount, workProfiles[w.MediaType].CountUnit))
	}
	return strings.Join(parts, " · ")
}

// WorkFact 侧板「资料」的一行。
type WorkFact struct{ Label, Value string }

// WorkDetail 详情侧板。
type WorkDetail struct {
	GeneratedAt  time.Time
	Work         Work
	Description  string
	Taggable     bool
	Tags         []TagRow
	Facts        []WorkFact
	LastProgress *int32
	Watches      []WorkWatchRow
}

// GetWork 详情侧板; 不在片库报 ErrWorkNotFound。
func (s *WorkService) GetWork(ctx context.Context, mediaType string, id int64) (WorkDetail, error) {
	t, err := lookupMediaTable(mediaType)
	if err != nil {
		return WorkDetail{}, invalidQueryError("不认识的类型: " + mediaType)
	}
	if id < 1 {
		return WorkDetail{}, ErrWorkNotFound
	}
	rows, found, err := s.repo.LoadWork(ctx, t, id, workWatchLimit)
	if err != nil {
		return WorkDetail{}, err
	}
	if !found {
		return WorkDetail{}, ErrWorkNotFound
	}
	return WorkDetail{
		GeneratedAt: s.now(), Work: s.toWork(rows.Work), Description: rows.Text.Description,
		Taggable: t.TagTable != "", Tags: rows.Tags, Facts: workFacts(t, rows),
		LastProgress: rows.LastProgress, Watches: rows.Watches,
	}, nil
}

// workFacts 填了的各项, 最后是编号与入库时刻。
func workFacts(t mediaTable, rows WorkDetailRows) []WorkFact {
	var out []WorkFact
	for i, f := range t.profile().Facts {
		value := rows.Text.Facts[i]
		if value == "" {
			continue
		}
		if f.Display != nil {
			value = f.Display(value)
		}
		if f.Unit != "" {
			value += " " + f.Unit
		}
		out = append(out, WorkFact{Label: f.Label, Value: value})
	}
	out = append(out, WorkFact{Label: "编号", Value: fmt.Sprint(rows.Work.ID)})
	if at := rows.Work.AddedAt; at != nil {
		out = append(out, WorkFact{Label: "入库", Value: at.In(siteZone).Format(minuteLayout)})
	}
	return out
}
