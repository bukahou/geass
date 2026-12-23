package admin

import (
	"cmp"
	"context"
	"slices"
	"time"
)

const qualityPageSize = 20

// QualityService 画质页的取数与口径, 以及画质标记 (quality_mark.go)。规则本身在 quality_rule.go。
//
// 每次把看画质的作品整个取来在内存里筛选、排序: 「少了一截」要看一部作品所有的集, 写成 SQL 就得把规则另抄一份。
type QualityService struct {
	repo  *Repository
	works *WorkService
	now   func() time.Time
}

// NewQualityService 构造; works 用来取这一页作品的标题、封面与观看数。
func NewQualityService(repo *Repository, works *WorkService) *QualityService {
	return &QualityService{repo: repo, works: works, now: time.Now}
}

// ListQuality 画质页。条件不成立报 invalidQueryError; 页码超过最后一页时 Items 为空。
func (s *QualityService) ListQuality(ctx context.Context, q QualityQuery, page int32) (QualityPage, error) {
	if err := q.validate(); err != nil {
		return QualityPage{}, err
	}
	if page < 1 {
		return QualityPage{}, invalidQueryError("页码从 1 开始")
	}
	all, err := s.repo.loadQualities(ctx, nil)
	if err != nil {
		return QualityPage{}, err
	}
	out := qualityOverview(all, q)
	out.GeneratedAt = s.now()

	matched, err := s.selectWorks(ctx, all, q)
	if err != nil {
		return QualityPage{}, err
	}
	out.Total = int64(len(matched))
	for _, w := range matched {
		if w.Measured {
			out.Selectable++
		}
	}
	out.PageCount = int32(max(1, (len(matched)+qualityPageSize-1)/qualityPageSize))
	from := min(int64(page-1)*qualityPageSize, out.Total)
	shown := matched[from:min(from+qualityPageSize, out.Total)]
	works, err := s.works.worksByRef(ctx, qualityRefs(shown))
	if err != nil {
		return QualityPage{}, err
	}
	for _, w := range shown {
		// 刚好在这两次查询之间被删掉的作品不列
		if work, ok := works[w.workRef]; ok {
			out.Items = append(out.Items, QualityItem{Work: work, Quality: w})
		}
	}
	return out, nil
}

// qualityOverview 各类、各栏的数量。
func qualityOverview(all []workQuality, q QualityQuery) QualityPage {
	out := QualityPage{Overall: QualityStat{Low: map[lowReason]int64{}}, Counts: map[QualityState]int64{}}
	index := map[string]int{}
	for _, t := range mediaTables {
		if t.Quality.Kind != qualityNone {
			index[t.Type] = len(out.Types)
			out.Types = append(out.Types, QualityStat{MediaType: t.Type, Low: map[lowReason]int64{}})
		}
	}
	for _, w := range all {
		for _, stat := range []*QualityStat{&out.Overall, &out.Types[index[w.MediaType]]} {
			stat.Total++
			if !w.Measured {
				stat.Unmeasured++
			} else if low := w.low(q.BitrateLineK); low != lowNone {
				stat.Low[low]++
			}
		}
		if q.MediaType == "" || w.MediaType == q.MediaType {
			for _, state := range qualityStates {
				if w.inState(state, q.BitrateLineK) {
					out.Counts[state]++
				}
			}
		}
		if w.mark() == markReplace {
			out.ReplaceTotal++
		}
		for _, e := range w.Episodes {
			if out.MeasuredAt == nil || e.MeasuredAt.After(*out.MeasuredAt) {
				out.MeasuredAt = &e.MeasuredAt
			}
		}
	}
	return out
}

// QualitySelectionItem 换源清单的一行。
type QualitySelectionItem struct {
	Quality workQuality
	Title   string
}

// ListQualitySelection 符合条件的全部作品, 不分页; 还没量的不能标, 不在内。
func (s *QualityService) ListQualitySelection(ctx context.Context, q QualityQuery) ([]QualitySelectionItem, error) {
	if err := q.validate(); err != nil {
		return nil, err
	}
	all, err := s.repo.loadQualities(ctx, nil)
	if err != nil {
		return nil, err
	}
	matched, err := s.selectWorks(ctx, all, q)
	if err != nil {
		return nil, err
	}
	matched = slices.DeleteFunc(matched, func(w workQuality) bool { return !w.Measured })
	names, err := s.repo.listWorkNames(ctx, qualityRefs(matched))
	if err != nil {
		return nil, err
	}
	out := make([]QualitySelectionItem, 0, len(matched))
	for _, w := range matched {
		if name, ok := names[w.workRef]; ok {
			out = append(out, QualitySelectionItem{Quality: w, Title: name.Title})
		}
	}
	return out, nil
}

// WorkTally 一项要处理的事有多少部, 按类型从多到少。
type WorkTally struct {
	Total  int64
	ByType []TypeCount
}

// QualityTodo 画质上还没处理的: 少了一截的、偏低的 (码率线用默认值)。
type QualityTodo struct{ Short, Low WorkTally }

// Todo 总览与左边栏用。
func (s *QualityService) Todo(ctx context.Context) (QualityTodo, error) {
	all, err := s.repo.loadQualities(ctx, nil)
	if err != nil {
		return QualityTodo{}, err
	}
	tally := func(state QualityState) WorkTally {
		var out WorkTally
		for _, w := range all { // 已按类型排在一起
			if !w.inState(state, defaultBitrateLineK) {
				continue
			}
			out.Total++
			if n := len(out.ByType); n == 0 || out.ByType[n-1].MediaType != w.MediaType {
				out.ByType = append(out.ByType, TypeCount{MediaType: w.MediaType})
			}
			out.ByType[len(out.ByType)-1].Count++
		}
		slices.SortStableFunc(out.ByType, func(a, b TypeCount) int { return cmp.Compare(b.Count, a.Count) })
		return out
	}
	return QualityTodo{Short: tally(qualityShort), Low: tally(qualityPending)}, nil
}

// WorkQuality 一部作品的画质; nil = 这一类不看画质, 或不在片库。
func (s *QualityService) WorkQuality(ctx context.Context, ref workRef) (*workQuality, error) {
	if t, err := lookupMediaTable(ref.MediaType); err != nil || t.Quality.Kind == qualityNone {
		return nil, nil
	}
	works, err := s.repo.loadQualities(ctx, []workRef{ref})
	if err != nil || len(works) == 0 {
		return nil, err
	}
	return &works[0], nil
}

func qualityRefs(works []workQuality) []workRef {
	out := make([]workRef, 0, len(works))
	for _, w := range works {
		out = append(out, w.workRef)
	}
	return out
}
