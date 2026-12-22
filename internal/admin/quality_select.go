package admin

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"
)

// 画质页的条件: 分哪几栏、怎么筛、怎么排。

// QualityState 画质页的一栏。
type QualityState string

const (
	qualityPending    QualityState = "pending"
	qualityReplace    QualityState = "replace"
	qualityAccepted   QualityState = "accepted"
	qualityShort      QualityState = "short"
	qualityUnmeasured QualityState = "unmeasured"
	qualityAll        QualityState = "all"
)

var qualityStates = []QualityState{qualityPending, qualityReplace, qualityAccepted, qualityShort, qualityUnmeasured, qualityAll}

// QualitySort 画质列表的排序。
type QualitySort string

const (
	sortWorstQuality   QualitySort = "worst"
	sortQualityWatched QualitySort = "watched_seconds"
	sortQualityAdded   QualitySort = "added_at"
)

// QualityQuery 画质页的筛选。
type QualityQuery struct {
	MediaType    string // 空 = 不限
	State        QualityState
	Low          lowReason // lowNone = 不限
	BitrateLineK int32
	Sort         QualitySort
}

// QualityStat 一类里各有多少部; 标没标都算。
type QualityStat struct {
	MediaType  string // 空 = 合计
	Total      int64
	Low        map[lowReason]int64
	Unmeasured int64
}

// QualityItem 画质列表的一行。
type QualityItem struct {
	Work    Work
	Quality workQuality
}

// QualityPage 画质页的一页。
type QualityPage struct {
	GeneratedAt  time.Time
	MeasuredAt   *time.Time
	Items        []QualityItem
	Total        int64
	Selectable   int64
	PageCount    int32
	Overall      QualityStat
	Types        []QualityStat
	Counts       map[QualityState]int64
	ReplaceTotal int64
}

// inState 在不在这一栏里。标记只看还有效的。
func (w workQuality) inState(state QualityState, lineK int32) bool {
	switch state {
	case qualityPending:
		return w.mark() == markNone && w.low(lineK) != lowNone
	case qualityShort:
		return w.mark() == markNone && len(w.Short) > 0
	case qualityReplace:
		return w.mark() == markReplace
	case qualityAccepted:
		return w.mark() == markAccepted
	case qualityUnmeasured:
		return !w.Measured
	default:
		return true
	}
}

// selectWorks 符合条件的作品, 按要的次序排好。
func (s *QualityService) selectWorks(ctx context.Context, all []workQuality, q QualityQuery) ([]workQuality, error) {
	var out []workQuality
	for _, w := range all {
		if (q.MediaType == "" || w.MediaType == q.MediaType) && w.inState(q.State, q.BitrateLineK) && (q.Low == lowNone || w.low(q.BitrateLineK) == q.Low) {
			out = append(out, w)
		}
	}
	worst := compareWorst
	if q.State == qualityShort {
		worst = func(a, b workQuality) int { return cmp.Or(cmp.Compare(b.mostLess(), a.mostLess()), compareWorst(a, b)) }
	}
	first := func(a, b workQuality) int { return 0 }
	switch q.Sort {
	case sortQualityAdded:
		first = func(a, b workQuality) int { return b.AddedAt.Compare(a.AddedAt) }
	case sortQualityWatched:
		totals, err := s.repo.WatchTotals(ctx)
		if err != nil {
			return nil, err
		}
		first = func(a, b workQuality) int {
			x, y := totals[a.workRef], totals[b.workRef]
			return cmp.Or(cmp.Compare(y.Seconds, x.Seconds), cmp.Compare(y.Viewers, x.Viewers))
		}
	}
	// 稳定排序: 同值时保持注册表顺序与编号, 翻页不重不漏
	slices.SortStableFunc(out, func(a, b workQuality) int {
		return cmp.Or(compareUnmeasuredLast(a, b), first(a, b), worst(a, b))
	})
	return out, nil
}

func compareUnmeasuredLast(a, b workQuality) int {
	switch {
	case a.Measured == b.Measured:
		return 0
	case a.Measured:
		return -1
	default:
		return 1
	}
}

// compareWorst 最差的在前: 清晰度低的 → 同一档里码率低的; 音频没有清晰度可比, 排在视频后面。
func compareWorst(a, b workQuality) int {
	rank := func(w workQuality) int {
		if w.Audio {
			return 1
		}
		return -int(clarityOf(w.Width, w.Height))
	}
	return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.BitrateK, b.BitrateK))
}

// mostLess 短得最多的那一集少了多少秒。
func (w workQuality) mostLess() int32 {
	var most int32
	for _, e := range w.Short {
		most = max(most, e.Less)
	}
	return most
}

// validate 条件不成立报 invalidQueryError。
func (q QualityQuery) validate() error {
	if q.MediaType != "" {
		t, err := lookupMediaTable(q.MediaType)
		if err != nil {
			return invalidQueryError("不认识的类型: " + q.MediaType)
		}
		if t.Quality.Kind == qualityNone {
			return invalidQueryError("这一类不看画质")
		}
	}
	if q.BitrateLineK < minBitrateLineK || q.BitrateLineK > maxBitrateLineK {
		return invalidQueryError(fmt.Sprintf("码率线要在 %d 到 %d 之间", minBitrateLineK, maxBitrateLineK))
	}
	return nil
}
