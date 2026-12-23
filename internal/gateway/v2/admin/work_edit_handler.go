package admin

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 改资料。操作人由下游从网关注入的身份里取 (client.NewMediaRequest 透传), 请求体里没有这一项。
// 能改哪些字段、怎么校验都在下游, 这里只把「没写」与「写了空的」分开: 没写的直接 400。

// editConflictCode 看到的与库里现在的不同; 客户端据此让人选用哪个。
const editConflictCode = "edit_conflict"

// ListAdminWorkSelection GET /api/v2/admin/works/selection —— 选中全部 / 逐个补资料。
func (h *Handler) ListAdminWorkSelection(ctx context.Context, req api.ListAdminWorkSelectionRequestObject) (api.ListAdminWorkSelectionResponseObject, error) {
	p := req.Params
	filter, _, err := toListWorksRequest(api.ListAdminWorksParams{
		Scope: p.Scope, Type: p.Type, Missing: p.Missing, Watched: p.Watched, Tag: p.Tag, Q: p.Q, Sort: p.Sort,
	})
	if err != nil {
		return nil, err
	}
	resp, err := h.report.ListWorkSelection(ctx, client.NewMediaRequest(ctx, &adminv1.ListWorkSelectionRequest{Filter: filter}))
	if err != nil {
		return nil, err
	}
	out, err := toWorkSelection(resp.Msg)
	if err != nil {
		return nil, err
	}
	return api.ListAdminWorkSelection200JSONResponse(out), nil
}

// GetAdminWorkForm GET /api/v2/admin/works/{mediaType}/{mediaId}/form —— 改一部作品的表单。
func (h *Handler) GetAdminWorkForm(ctx context.Context, req api.GetAdminWorkFormRequestObject) (api.GetAdminWorkFormResponseObject, error) {
	mediaType, err := workType(req.MediaType)
	if err != nil {
		return nil, err
	}
	resp, err := h.report.GetWorkForm(ctx, client.NewMediaRequest(ctx, &adminv1.GetWorkFormRequest{MediaType: mediaType, MediaId: req.MediaId}))
	if err != nil {
		return nil, err
	}
	out, err := toWorkForm(resp.Msg)
	if err != nil {
		return nil, err
	}
	return api.GetAdminWorkForm200JSONResponse(out), nil
}

// SaveAdminWork PATCH /api/v2/admin/works/{mediaType}/{mediaId} —— 改一部作品。
func (h *Handler) SaveAdminWork(ctx context.Context, req api.SaveAdminWorkRequestObject) (api.SaveAdminWorkResponseObject, error) {
	mediaType, err := workType(req.MediaType)
	if err != nil {
		return nil, err
	}
	in := &adminv1.SaveWorkRequest{MediaType: mediaType, MediaId: req.MediaId, AddTagIds: req.Body.AddTagIds, RemoveTagIds: req.Body.RemoveTagIds}
	for _, c := range req.Body.Changes {
		if c.To == nil {
			return nil, shared.BadRequest("没有写要改成什么: " + c.Key)
		}
		in.Changes = append(in.Changes, &adminv1.FieldChange{Key: c.Key, From: c.From, To: *c.To})
	}
	resp, err := h.report.SaveWork(ctx, client.NewMediaRequest(ctx, in))
	if conflict := toEditConflict(err); conflict != nil {
		return api.SaveAdminWork409JSONResponse(*conflict), nil
	}
	if err != nil {
		return nil, err
	}
	return api.SaveAdminWork200JSONResponse(toSaveResult(resp.Msg.GetOutcome())), nil
}

// GetAdminBulkForm POST /api/v2/admin/works/bulk-form —— 批量改的表单。
func (h *Handler) GetAdminBulkForm(ctx context.Context, req api.GetAdminBulkFormRequestObject) (api.GetAdminBulkFormResponseObject, error) {
	mediaType, err := workType(req.Body.MediaType)
	if err != nil {
		return nil, err
	}
	resp, err := h.report.GetBulkForm(ctx, client.NewMediaRequest(ctx, &adminv1.GetBulkFormRequest{MediaType: mediaType, MediaIds: req.Body.MediaIds}))
	if err != nil {
		return nil, err
	}
	out, err := toBulkForm(req.Body.MediaType, resp.Msg)
	if err != nil {
		return nil, err
	}
	return api.GetAdminBulkForm200JSONResponse(out), nil
}

// SaveAdminWorks PATCH /api/v2/admin/works —— 批量改。
func (h *Handler) SaveAdminWorks(ctx context.Context, req api.SaveAdminWorksRequestObject) (api.SaveAdminWorksResponseObject, error) {
	mediaType, err := workType(req.Body.MediaType)
	if err != nil {
		return nil, err
	}
	in := &adminv1.SaveWorksRequest{MediaType: mediaType, MediaIds: req.Body.MediaIds, AddTagIds: req.Body.AddTagIds, RemoveTagIds: req.Body.RemoveTagIds}
	if fill := req.Body.Fill; fill != nil {
		in.Fill = &adminv1.FillField{Key: fill.Key, Value: fill.Value, Overwrite: fill.Overwrite}
		if fill.Overwrite && fill.Filled == nil {
			return nil, shared.BadRequest("要盖掉已有的内容时, 要说清已经填了几部")
		}
		if fill.Filled != nil {
			in.Fill.Filled = *fill.Filled
		}
	}
	resp, err := h.report.SaveWorks(ctx, client.NewMediaRequest(ctx, in))
	if conflict := toEditConflict(err); conflict != nil {
		return api.SaveAdminWorks409JSONResponse(*conflict), nil
	}
	if err != nil {
		return nil, err
	}
	return api.SaveAdminWorks200JSONResponse(toSaveResult(resp.Msg.GetOutcome())), nil
}

// toEditConflict 下游说「被别人改过」时翻成 409 的响应体; 不是这种错误给 nil。
func toEditConflict(err error) *api.AdminEditConflict {
	var e *connect.Error
	if !errors.As(err, &e) || e.Code() != connect.CodeAborted {
		return nil
	}
	out := &api.AdminEditConflict{Code: editConflictCode, Message: e.Message()}
	for _, d := range e.Details() {
		value, detailErr := d.Value()
		if detailErr != nil {
			continue
		}
		conflict, ok := value.(*adminv1.EditConflict)
		if !ok || len(conflict.GetItems()) == 0 {
			continue
		}
		items := make([]api.AdminFieldConflict, 0, len(conflict.GetItems()))
		for _, it := range conflict.GetItems() {
			items = append(items, api.AdminFieldConflict{Key: it.GetKey(), Label: it.GetLabel(), Current: it.GetCurrent(), CurrentText: it.GetCurrentText()})
		}
		out.Conflicts = &items
	}
	return out
}
