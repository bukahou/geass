package admin

import (
	"fmt"
	"slices"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

func toQualityPage(m *adminv1.ListQualityResponse, view qualityView) (api.AdminQualityPage, error) {
	line, counts := m.GetBitrateLine(), m.GetCounts()
	out := api.AdminQualityPage{
		GeneratedAt: m.GetGeneratedAt().AsTime(), MeasuredAt: timePtr(m.GetMeasuredAt()), State: view.state, Sort: view.sort,
		Total: m.GetTotal(), Selectable: m.GetSelectable(), Page: view.page, PageSize: m.GetPageSize(), PageCount: m.GetPageCount(),
		Overall: toQualityStat(m.GetOverall()), Types: make([]api.AdminQualityTypeStat, 0, len(m.GetTypes())),
		Counts: api.AdminQualityStateCounts{
			Pending: counts.GetPending(), Replace: counts.GetReplace(), Accepted: counts.GetAccepted(),
			Short: counts.GetShort(), Unmeasured: counts.GetUnmeasured(), All: counts.GetAll(),
		},
		ReplaceTotal: m.GetReplaceTotal(),
		BitrateLine: api.AdminBitrateLine{
			Value: line.GetValueK(), Default: line.GetDefaultK(), Min: line.GetMinK(), Max: line.GetMaxK(), Step: line.GetStepK(),
		},
		AudioLineK: m.GetAudioLineK(), MarkLimit: m.GetMarkLimit(), Items: make([]api.AdminQualityItem, 0, len(m.GetWorks())),
	}
	for _, stat := range m.GetTypes() {
		mt := shared.ContractMediaType(stat.GetMediaType())
		if mt == "" {
			return api.AdminQualityPage{}, fmt.Errorf("不认识的作品类型: %q", stat.GetMediaType())
		}
		out.Types = append(out.Types, api.AdminQualityTypeStat{MediaType: mt, Private: shared.IsAdultType(mt), Stat: toQualityStat(stat)})
	}
	slices.SortStableFunc(out.Types, func(a, b api.AdminQualityTypeStat) int { return typeRank(a.MediaType) - typeRank(b.MediaType) })
	for _, item := range m.GetWorks() {
		work, err := toWork(item.GetWork())
		if err != nil {
			return api.AdminQualityPage{}, err
		}
		quality, err := toWorkQuality(item.GetQuality())
		if err != nil {
			return api.AdminQualityPage{}, err
		}
		out.Items = append(out.Items, api.AdminQualityItem{Work: work, Quality: quality})
	}
	return out, nil
}

func toQualityStat(s *adminv1.QualityTypeStat) api.AdminQualityStat {
	out := api.AdminQualityStat{
		Total: s.GetTotal(), Sd: s.GetSd(), Hd: s.GetHd(), LowBitrate: s.GetLowBitrate() + s.GetLowAudio(), Unmeasured: s.GetUnmeasured(),
	}
	out.Low = out.Sd + out.Hd + out.LowBitrate
	out.Good = out.Total - out.Unmeasured - out.Low
	return out
}

// toWorkQuality 认不出的取值报错: 悄悄丢掉「为什么偏低」, 页面上的颜色与数就对不上了。
func toWorkQuality(q *adminv1.WorkQuality) (api.AdminWorkQuality, error) {
	mark, ok := contractKey(qualityMarkEnums, q.GetMark())
	if !ok {
		return api.AdminWorkQuality{}, fmt.Errorf("不认识的画质标记: %v", q.GetMark())
	}
	out := api.AdminWorkQuality{Measured: q.GetMeasured(), Mark: mark, Notes: append([]string{}, q.GetNotes()...)}
	if !q.GetMeasured() {
		return out, nil
	}
	if q.GetLowReason() != adminv1.LowReason_LOW_REASON_UNSPECIFIED {
		low, ok := contractKey(lowReasonEnums, q.GetLowReason())
		if !ok {
			return api.AdminWorkQuality{}, fmt.Errorf("不认识的偏低原因: %v", q.GetLowReason())
		}
		out.LowReason = &low
	}
	if q.GetWidth() > 0 {
		out.Width, out.Height = ptr(q.GetWidth()), ptr(q.GetHeight())
	}
	out.Clarity, out.BitrateK, out.SourceBitrateK = ptr(q.GetClarity()), ptr(q.GetBitrateK()), q.SourceBitrateK
	out.Seconds, out.NormalSeconds, out.Episodes = ptr(q.GetSeconds()), ptr(q.GetNormalSeconds()), ptr(q.GetEpisodes())
	out.ShortText = shared.OptStr(q.GetShortText())
	return out, nil
}

func toQualitySelection(m *adminv1.ListQualitySelectionResponse) (api.AdminQualitySelection, error) {
	out := api.AdminQualitySelection{Items: make([]api.AdminQualitySelectionItem, 0, len(m.GetItems()))}
	for _, item := range m.GetItems() {
		mt := shared.ContractMediaType(item.GetMediaType())
		if mt == "" {
			return api.AdminQualitySelection{}, fmt.Errorf("不认识的作品类型: %q", item.GetMediaType())
		}
		one := api.AdminQualitySelectionItem{MediaType: mt, MediaId: item.GetMediaId(), Title: item.GetTitle(), BitrateK: item.GetBitrateK()}
		if item.GetWidth() > 0 {
			one.Width, one.Height = ptr(item.GetWidth()), ptr(item.GetHeight())
		}
		out.Items = append(out.Items, one)
	}
	return out, nil
}

func toWorkTally(t *adminv1.WorkTally) api.AdminWorkTally {
	out := api.AdminWorkTally{Total: t.GetTotal(), ByType: make([]api.AdminTypeCount, 0, len(t.GetByType()))}
	for _, c := range t.GetByType() {
		if mt := shared.ContractMediaType(c.GetMediaType()); mt != "" {
			out.ByType = append(out.ByType, api.AdminTypeCount{MediaType: mt, Count: c.GetCount()})
		}
	}
	return out
}

// contractKey 下游枚举 → 契约枚举 (上面几张表的逆查)。
func contractKey[K, E comparable](enums map[K]E, want E) (K, bool) {
	for key, enum := range enums {
		if enum == want {
			return key, true
		}
	}
	var none K
	return none, false
}
