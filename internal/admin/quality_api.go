package admin

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/identity"
)

var qualityStatesByEnum = map[adminv1.QualityState]QualityState{
	adminv1.QualityState_QUALITY_STATE_UNSPECIFIED: qualityPending,
	adminv1.QualityState_QUALITY_STATE_PENDING:     qualityPending,
	adminv1.QualityState_QUALITY_STATE_REPLACE:     qualityReplace,
	adminv1.QualityState_QUALITY_STATE_ACCEPTED:    qualityAccepted,
	adminv1.QualityState_QUALITY_STATE_SHORT:       qualityShort,
	adminv1.QualityState_QUALITY_STATE_UNMEASURED:  qualityUnmeasured,
	adminv1.QualityState_QUALITY_STATE_ALL:         qualityAll,
}

var qualitySortsByEnum = map[adminv1.QualitySort]QualitySort{
	adminv1.QualitySort_QUALITY_SORT_UNSPECIFIED:     sortWorstQuality,
	adminv1.QualitySort_QUALITY_SORT_WORST:           sortWorstQuality,
	adminv1.QualitySort_QUALITY_SORT_WATCHED_SECONDS: sortQualityWatched,
	adminv1.QualitySort_QUALITY_SORT_ADDED_AT:        sortQualityAdded,
}

var lowReasonEnums = map[lowReason]adminv1.LowReason{
	lowNone:    adminv1.LowReason_LOW_REASON_UNSPECIFIED,
	lowSD:      adminv1.LowReason_LOW_REASON_SD,
	lowHD:      adminv1.LowReason_LOW_REASON_HD,
	lowBitrate: adminv1.LowReason_LOW_REASON_BITRATE,
	lowAudio:   adminv1.LowReason_LOW_REASON_AUDIO,
}

var qualityMarkEnums = map[qualityMark]adminv1.QualityMark{
	markNone:     adminv1.QualityMark_QUALITY_MARK_NONE,
	markReplace:  adminv1.QualityMark_QUALITY_MARK_REPLACE,
	markAccepted: adminv1.QualityMark_QUALITY_MARK_ACCEPTED,
}

// keyOfEnum 逆着查上面两张表。
func keyOfEnum[K, E comparable](enums map[K]E, want E) (K, bool) {
	for key, enum := range enums {
		if enum == want {
			return key, true
		}
	}
	var none K
	return none, false
}

// qualityQueryOf 认不出的取值报 invalidQueryError, 不当成没给。
func qualityQueryOf(f *adminv1.QualityFilter) (QualityQuery, error) {
	q := QualityQuery{MediaType: f.GetMediaType(), BitrateLineK: defaultBitrateLineK}
	var ok bool
	if q.State, ok = qualityStatesByEnum[f.GetState()]; !ok {
		return q, invalidQueryError("不认识的一栏")
	}
	if q.Sort, ok = qualitySortsByEnum[f.GetSort()]; !ok {
		return q, invalidQueryError("不认识的排序")
	}
	if q.Low, ok = keyOfEnum(lowReasonEnums, f.GetLowReason()); !ok {
		return q, invalidQueryError("不认识的清晰度")
	}
	if f != nil && f.BitrateLineK != nil {
		q.BitrateLineK = *f.BitrateLineK
	}
	return q, nil
}

// ListQuality 画质页。
func (a *API) ListQuality(ctx context.Context, req *connect.Request[adminv1.ListQualityRequest]) (*connect.Response[adminv1.ListQualityResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	q, err := qualityQueryOf(req.Msg.GetFilter())
	if err != nil {
		return nil, workError(ctx, err)
	}
	page, err := a.quality.ListQuality(ctx, q, req.Msg.GetPage())
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.ListQualityResponse{
		GeneratedAt: timestamppb.New(page.GeneratedAt), MeasuredAt: optTimestamp(page.MeasuredAt),
		Total: page.Total, Selectable: page.Selectable, PageSize: qualityPageSize, PageCount: page.PageCount,
		Overall: qualityStatToProto(page.Overall),
		Counts: &adminv1.QualityStateCounts{
			Pending: page.Counts[qualityPending], Replace: page.Counts[qualityReplace], Accepted: page.Counts[qualityAccepted],
			Short: page.Counts[qualityShort], Unmeasured: page.Counts[qualityUnmeasured], All: page.Counts[qualityAll],
		},
		ReplaceTotal: page.ReplaceTotal,
		BitrateLine: &adminv1.BitrateLine{
			ValueK: q.BitrateLineK, DefaultK: defaultBitrateLineK, MinK: minBitrateLineK, MaxK: maxBitrateLineK, StepK: bitrateLineStepK,
		},
		AudioLineK: audioBitrateLineK, MarkLimit: qualityMarkLimit,
	}
	for _, item := range page.Items {
		resp.Works = append(resp.Works, &adminv1.QualityListItem{Work: workToProto(item.Work), Quality: qualityToProto(item.Quality, q.BitrateLineK)})
	}
	for _, stat := range page.Types {
		resp.Types = append(resp.Types, qualityStatToProto(stat))
	}
	return connect.NewResponse(resp), nil
}

// ListQualitySelection 选中全部 / 换源清单。
func (a *API) ListQualitySelection(ctx context.Context, req *connect.Request[adminv1.ListQualitySelectionRequest]) (*connect.Response[adminv1.ListQualitySelectionResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	q, err := qualityQueryOf(req.Msg.GetFilter())
	if err != nil {
		return nil, workError(ctx, err)
	}
	items, err := a.quality.ListQualitySelection(ctx, q)
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.ListQualitySelectionResponse{}
	for _, item := range items {
		w := item.Quality
		resp.Items = append(resp.Items, &adminv1.QualitySelectionItem{
			MediaType: w.MediaType, MediaId: w.ID, Title: item.Title, Width: w.Width, Height: w.Height, BitrateK: w.BitrateK,
		})
	}
	return connect.NewResponse(resp), nil
}

// SetQualityMarks 标记画质。操作人取自网关注入的身份, ⛔ 不收请求体里的。
func (a *API) SetQualityMarks(ctx context.Context, req *connect.Request[adminv1.SetQualityMarksRequest]) (*connect.Response[adminv1.SetQualityMarksResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	actor, err := identity.UserIDFromHeader(req.Header())
	if err != nil {
		return nil, err
	}
	// 没给标记不能当成「撤销」
	mark, ok := keyOfEnum(qualityMarkEnums, req.Msg.GetMark())
	if !ok {
		return nil, workError(ctx, invalidQueryError("没有说标成什么"))
	}
	refs := make([]workRef, 0, len(req.Msg.GetWorks()))
	for _, w := range req.Msg.GetWorks() {
		refs = append(refs, workRef{MediaType: w.GetMediaType(), ID: w.GetMediaId()})
	}
	result, err := a.quality.SetMarks(ctx, actor, mark, refs)
	if err != nil {
		return nil, workError(ctx, err)
	}
	return connect.NewResponse(&adminv1.SetQualityMarksResponse{Changed: result.Changed, Unchanged: result.Unchanged}), nil
}

func qualityStatToProto(s QualityStat) *adminv1.QualityTypeStat {
	return &adminv1.QualityTypeStat{
		MediaType: s.MediaType, Total: s.Total, Sd: s.Low[lowSD], Hd: s.Low[lowHD], LowBitrate: s.Low[lowBitrate], LowAudio: s.Low[lowAudio], Unmeasured: s.Unmeasured,
	}
}

func qualityToProto(w workQuality, bitrateLineK int32) *adminv1.WorkQuality {
	out := &adminv1.WorkQuality{Measured: w.Measured, Mark: qualityMarkEnums[w.mark()]}
	if !w.Measured {
		return out
	}
	out.Clarity, out.LowReason = w.clarityName(), lowReasonEnums[w.low(bitrateLineK)]
	out.Width, out.Height, out.BitrateK = w.Width, w.Height, w.BitrateK
	if k := w.paddedSource(); k > 0 {
		out.SourceBitrateK = &k
	}
	out.Seconds, out.NormalSeconds, out.Episodes = int64(w.Seconds), int64(w.normalSeconds()), int32(max(1, len(w.Episodes)))
	out.ShortText, out.Notes = w.shortText(), w.notes()
	return out
}
