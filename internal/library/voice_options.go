package library

import (
	"sort"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// voiceFilterOptions 筛选项 (纯函数)。
//
// ⭐ 每个部数 = 只用那一个条件、按默认顺序 (voiceOrders[0]) 时列表的 total ——
// 都经 VoiceCriteria.admits 数, 与列表同一个判定函数, ⛔ 不另写一套计数规则。
// ⭐ 标签与作者的「有哪些」按这一库全部各集算 (不受默认顺序的排除影响), 部数可以是 0:
// 否则全是低分的那个标签会从筛选条上消失, 换成别的顺序时也选不到它。
func voiceFilterOptions(voiceType string, rows []voiceRow) *libraryv1.GetVoiceFilterOptionsResponse {
	def := voiceOrders[0]
	count := func(c VoiceCriteria) int32 {
		c.VoiceType = voiceType
		var n int32
		for _, r := range rows {
			if c.admits(r, def) {
				n++
			}
		}
		return n
	}

	out := &libraryv1.GetVoiceFilterOptionsResponse{
		Total:  count(VoiceCriteria{}),
		Orders: append([]libraryv1.VoiceOrder(nil), voiceOrders...),
	}

	tagSet := map[int64]bool{}
	authorSet := map[string]bool{}
	for _, r := range rows {
		for _, t := range r.TagIDs {
			tagSet[t] = true
		}
		for _, a := range r.Authors {
			authorSet[a] = true
		}
	}
	for t := range tagSet {
		out.Tags = append(out.Tags, &libraryv1.VoiceTagCount{TagId: t, Count: count(VoiceCriteria{TagIDs: []int64{t}})})
	}
	sort.Slice(out.Tags, func(i, j int) bool {
		a, b := out.Tags[i], out.Tags[j]
		if a.GetCount() != b.GetCount() {
			return a.GetCount() > b.GetCount()
		}
		return a.GetTagId() < b.GetTagId()
	})
	out.UntaggedCount = count(VoiceCriteria{NoTags: true})

	for a := range authorSet {
		out.Authors = append(out.Authors, &libraryv1.VoiceAuthorCount{Name: a, Count: count(VoiceCriteria{Author: a})})
	}
	sort.Slice(out.Authors, func(i, j int) bool {
		a, b := out.Authors[i], out.Authors[j]
		if a.GetCount() != b.GetCount() {
			return a.GetCount() > b.GetCount()
		}
		return a.GetName() < b.GetName()
	})

	for _, k := range voiceSeriesKinds {
		out.SeriesKinds = append(out.SeriesKinds, &libraryv1.VoiceSeriesKindCount{Kind: k, Count: count(VoiceCriteria{SeriesKind: k})})
	}
	for _, st := range voiceListenStatuses {
		out.ListenStatuses = append(out.ListenStatuses, &libraryv1.VoiceListenStatusCount{Status: st, Count: count(VoiceCriteria{ListenStatus: st})})
	}
	for _, rr := range voiceRatingRanges {
		out.Ratings = append(out.Ratings, &libraryv1.VoiceRatingRangeCount{Range: rr, Count: count(VoiceCriteria{Rating: rr})})
	}
	for _, d := range voiceDurationRanges {
		out.Durations = append(out.Durations, &libraryv1.VoiceDurationRangeOption{
			Range: d.key, MinSeconds: d.minSec, MaxSeconds: d.maxSec, Count: count(VoiceCriteria{Duration: d.key}),
		})
	}
	out.FavoriteCount = count(VoiceCriteria{FavoritesOnly: true})
	return out
}
