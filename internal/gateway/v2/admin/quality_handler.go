package admin

import (
	"context"
	"fmt"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 画质页。与作品页一样, 认不出的取值在这里逐个拒绝, ⛔ 不当成没给。

// ListAdminQuality GET /api/v2/admin/quality —— 后台画质页。
func (h *Handler) ListAdminQuality(ctx context.Context, req api.ListAdminQualityRequestObject) (api.ListAdminQualityResponseObject, error) {
	p := req.Params
	filter, view, err := toQualityFilter(p.Type, p.State, p.Low, p.Line, p.Sort)
	if err != nil {
		return nil, err
	}
	view.page = 1
	if p.Page != nil {
		view.page = *p.Page
	}
	if view.page < 1 {
		return nil, shared.BadRequest("页码从 1 开始")
	}
	resp, err := h.report.ListQuality(ctx, client.NewMediaRequest(ctx, &adminv1.ListQualityRequest{Filter: filter, Page: view.page}))
	if err != nil {
		return nil, err
	}
	out, err := toQualityPage(resp.Msg, view)
	if err != nil {
		return nil, err
	}
	return api.ListAdminQuality200JSONResponse(out), nil
}

// ListAdminQualitySelection GET /api/v2/admin/quality/selection —— 选中全部 / 换源清单。
func (h *Handler) ListAdminQualitySelection(ctx context.Context, req api.ListAdminQualitySelectionRequestObject) (api.ListAdminQualitySelectionResponseObject, error) {
	p := req.Params
	filter, _, err := toQualityFilter(p.Type, p.State, p.Low, p.Line, p.Sort)
	if err != nil {
		return nil, err
	}
	resp, err := h.report.ListQualitySelection(ctx, client.NewMediaRequest(ctx, &adminv1.ListQualitySelectionRequest{Filter: filter}))
	if err != nil {
		return nil, err
	}
	out, err := toQualitySelection(resp.Msg)
	if err != nil {
		return nil, err
	}
	return api.ListAdminQualitySelection200JSONResponse(out), nil
}

// SetAdminQualityMarks PUT /api/v2/admin/quality/marks —— 标记一批作品的画质。
// 操作人由下游从网关注入的身份里取 (client.NewMediaRequest 透传), 请求体里没有这一项。
func (h *Handler) SetAdminQualityMarks(ctx context.Context, req api.SetAdminQualityMarksRequestObject) (api.SetAdminQualityMarksResponseObject, error) {
	mark, ok := qualityMarkEnums[req.Body.Mark]
	if !ok {
		return nil, shared.BadRequest("不认识的标记")
	}
	in := &adminv1.SetQualityMarksRequest{Mark: mark}
	for i, w := range req.Body.Works {
		mediaType, err := workType(w.MediaType)
		if err != nil {
			return nil, shared.BadRequest(fmt.Sprintf("第 %d 项不认识的作品类型", i+1))
		}
		in.Works = append(in.Works, &adminv1.WorkRef{MediaType: mediaType, MediaId: w.MediaId})
	}
	resp, err := h.report.SetQualityMarks(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return nil, err
	}
	return api.SetAdminQualityMarks200JSONResponse{Changed: resp.Msg.GetChanged(), Unchanged: resp.Msg.GetUnchanged()}, nil
}

// qualityView 这一次实际用的栏、排序与页码, 写进响应: 客户端不用另猜默认值。
type qualityView struct {
	state api.AdminQualityState
	sort  api.AdminQualitySort
	page  int32
}

var qualityStateEnums = map[api.AdminQualityState]adminv1.QualityState{
	api.AdminQualityStatePending:    adminv1.QualityState_QUALITY_STATE_PENDING,
	api.AdminQualityStateReplace:    adminv1.QualityState_QUALITY_STATE_REPLACE,
	api.AdminQualityStateAccepted:   adminv1.QualityState_QUALITY_STATE_ACCEPTED,
	api.AdminQualityStateShort:      adminv1.QualityState_QUALITY_STATE_SHORT,
	api.AdminQualityStateUnmeasured: adminv1.QualityState_QUALITY_STATE_UNMEASURED,
	api.AdminQualityStateAll:        adminv1.QualityState_QUALITY_STATE_ALL,
}

var qualitySortEnums = map[api.AdminQualitySort]adminv1.QualitySort{
	api.AdminQualitySortWorst:          adminv1.QualitySort_QUALITY_SORT_WORST,
	api.AdminQualitySortWatchedSeconds: adminv1.QualitySort_QUALITY_SORT_WATCHED_SECONDS,
	api.AdminQualitySortAddedAt:        adminv1.QualitySort_QUALITY_SORT_ADDED_AT,
}

var lowReasonEnums = map[api.AdminLowReason]adminv1.LowReason{
	api.AdminLowReasonSd:      adminv1.LowReason_LOW_REASON_SD,
	api.AdminLowReasonHd:      adminv1.LowReason_LOW_REASON_HD,
	api.AdminLowReasonBitrate: adminv1.LowReason_LOW_REASON_BITRATE,
	api.AdminLowReasonAudio:   adminv1.LowReason_LOW_REASON_AUDIO,
}

var qualityMarkEnums = map[api.AdminQualityMark]adminv1.QualityMark{
	api.AdminQualityMarkNone:     adminv1.QualityMark_QUALITY_MARK_NONE,
	api.AdminQualityMarkReplace:  adminv1.QualityMark_QUALITY_MARK_REPLACE,
	api.AdminQualityMarkAccepted: adminv1.QualityMark_QUALITY_MARK_ACCEPTED,
}

func toQualityFilter(mt *api.MediaType, state *api.AdminQualityState, low *api.AdminLowReason, line *int32, sort *api.AdminQualitySort) (*adminv1.QualityFilter, qualityView, error) {
	view := qualityView{state: api.AdminQualityStatePending, sort: api.AdminQualitySortWorst}
	out := &adminv1.QualityFilter{BitrateLineK: line}
	fail := func(msg string) (*adminv1.QualityFilter, qualityView, error) {
		return nil, qualityView{}, shared.BadRequest(msg)
	}
	if mt != nil {
		mediaType, err := workType(*mt)
		if err != nil {
			return nil, qualityView{}, err
		}
		out.MediaType = mediaType
	}
	var ok bool
	if state != nil {
		view.state = *state
	}
	if out.State, ok = qualityStateEnums[view.state]; !ok {
		return fail("不认识的一栏")
	}
	if low != nil {
		if out.LowReason, ok = lowReasonEnums[*low]; !ok {
			return fail("不认识的清晰度")
		}
	}
	if sort != nil {
		view.sort = *sort
	}
	if out.Sort, ok = qualitySortEnums[view.sort]; !ok {
		return fail("不认识的排序")
	}
	return out, view, nil
}
