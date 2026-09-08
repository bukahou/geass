// Package diary 是 API v2 日记端点的 BFF 层。
//
// ⭐ 纯转发 + DTO 映射, ⛔ 无任何领域规则 —— 校验 (正文长度 / 心情范围 /
// 日期格式 / 关联作品白名单) 全在 diary 服务里。网关再校验一次只会多出
// 一个可能与下游不一致的地方。
package diary

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	diaryv1 "github.com/bukahou/geass/gen/diary/v1"
	"github.com/bukahou/geass/gen/diary/v1/diaryv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// dateLayout 与 diary 服务的 entry_date 格式一致。
const dateLayout = "2006-01-02"

// Handler 实现 v2 StrictServerInterface 的 diary 子集。
type Handler struct {
	diary diaryv1connect.DiaryServiceClient
}

// NewHandler 构造 diary BFF handler。
func NewHandler(d diaryv1connect.DiaryServiceClient) *Handler { return &Handler{diary: d} }

// ListDiary GET /api/v2/me/diary。
func (h *Handler) ListDiary(ctx context.Context, req api.ListDiaryRequestObject) (api.ListDiaryResponseObject, error) {
	page, size := shared.PageParams(req.Params.Limit, req.Params.Cursor)
	resp, err := h.diary.List(ctx, client.NewMediaRequest(ctx, &diaryv1.ListRequest{
		Page: page, PageSize: size,
		FromDate: dateStr(req.Params.From), ToDate: dateStr(req.Params.To),
	}))
	if err != nil {
		return nil, err
	}
	raw := resp.Msg.GetPage().GetItems()
	items := make([]api.DiaryEntry, 0, len(raw))
	for _, e := range raw {
		items = append(items, entryOf(e))
	}
	return api.ListDiary200JSONResponse{
		Items:      items,
		NextCursor: shared.OptStr(shared.NextCursor(req.Params.Limit, req.Params.Cursor, len(raw))),
	}, nil
}

// GetDiary GET /api/v2/me/diary/{id}。
func (h *Handler) GetDiary(ctx context.Context, req api.GetDiaryRequestObject) (api.GetDiaryResponseObject, error) {
	resp, err := h.diary.GetByID(ctx, client.NewMediaRequest(ctx, &diaryv1.GetByIDRequest{Id: req.Id}))
	if err != nil {
		return nil, err
	}
	return api.GetDiary200JSONResponse(entryOf(resp.Msg.GetEntry())), nil
}

// CreateDiary POST /api/v2/me/diary。
func (h *Handler) CreateDiary(ctx context.Context, req api.CreateDiaryRequestObject) (api.CreateDiaryResponseObject, error) {
	if req.Body == nil {
		return nil, shared.BadRequest("缺少请求体")
	}
	in := &diaryv1.CreateRequest{
		EntryDate: dateStr(req.Body.Date),
		Content:   req.Body.Content,
		Mood:      moodOf(req.Body.Mood),
		Media:     mediaRefOf(req.Body.Media),
	}
	resp, err := h.diary.Create(ctx, client.NewMediaRequest(ctx, in))
	if err != nil {
		return nil, err
	}
	return api.CreateDiary201JSONResponse(entryOf(resp.Msg.GetEntry())), nil
}

// UpdateDiary PUT /api/v2/me/diary/{id}。
//
// ⚠️ 契约里 DiaryInput 带 date, 但更新时【刻意忽略】它 —— 归属日不可改。
// ⛔ 不做成 400: 客户端把同一个表单对象用于新建与编辑是常态,
// 为一个它本来就不该改的字段报错只会逼客户端写分支。
func (h *Handler) UpdateDiary(ctx context.Context, req api.UpdateDiaryRequestObject) (api.UpdateDiaryResponseObject, error) {
	if req.Body == nil {
		return nil, shared.BadRequest("缺少请求体")
	}
	resp, err := h.diary.Update(ctx, client.NewMediaRequest(ctx, &diaryv1.UpdateRequest{
		Id:      req.Id,
		Content: req.Body.Content,
		Mood:    moodOf(req.Body.Mood),
		Media:   mediaRefOf(req.Body.Media),
	}))
	if err != nil {
		return nil, err
	}
	return api.UpdateDiary200JSONResponse(entryOf(resp.Msg.GetEntry())), nil
}

// DeleteDiary DELETE /api/v2/me/diary/{id}。
//
// ⚠️ 这里【不】把 not_found 吞成 204 (与收藏的幂等相反):
// 删日记是一次性的、有内容损失的操作, 客户端应当知道"这条本来就不在了" ——
// 那通常意味着它拿着一份过期的列表。
func (h *Handler) DeleteDiary(ctx context.Context, req api.DeleteDiaryRequestObject) (api.DeleteDiaryResponseObject, error) {
	if _, err := h.diary.Delete(ctx, client.NewMediaRequest(ctx, &diaryv1.DeleteRequest{Id: req.Id})); err != nil {
		return nil, err
	}
	return api.DeleteDiary204Response{}, nil
}

// ===== 映射 =====

func entryOf(e *diaryv1.DiaryEntry) api.DiaryEntry {
	if e == nil {
		return api.DiaryEntry{}
	}
	out := api.DiaryEntry{Id: e.GetId(), Content: e.GetContent()}
	if t, err := time.Parse(dateLayout, e.GetEntryDate()); err == nil {
		out.Date = openapi_types.Date{Time: t}
	}
	// ⛔ mood 为 0 时整个字段省略 —— 0 不是合法心情值, 发出去会被客户端
	// 渲染成一个不存在的表情。
	if m := e.GetMood(); m != 0 {
		v := int(m)
		out.Mood = &v
	}
	if m := e.GetMedia(); m != nil && m.GetMediaType() != "" {
		if mt := shared.ContractMediaType(m.GetMediaType()); mt != "" {
			out.Media = &api.MediaRef{MediaType: mt, MediaId: m.GetMediaId()}
			if info := e.GetMediaInfo(); info != nil {
				out.Card = &api.MediaCard{
					MediaType: mt, MediaId: m.GetMediaId(),
					Title: info.GetTitle(), CoverUrl: info.GetCoverUrl(),
				}
			}
		}
	}
	if ts := e.GetCreatedAt(); ts != nil {
		t := ts.AsTime()
		out.CreatedAt = &t
	}
	if ts := e.GetUpdatedAt(); ts != nil {
		t := ts.AsTime()
		out.UpdatedAt = &t
	}
	return out
}

func dateStr(d *openapi_types.Date) string {
	if d == nil {
		return ""
	}
	return d.Time.Format(dateLayout)
}

func moodOf(m *int) int32 {
	if m == nil {
		return 0
	}
	return int32(*m)
}

// mediaRefOf 把契约的作品坐标翻成下游写法。
//
// ⚠️ 类型认不出来时返回 nil (= 不关联) 而不是把原串透传 ——
// 下游会按白名单拒绝, 而那次拒绝的错误信息说不清是哪一步出的问题。
func mediaRefOf(m *api.MediaRef) *diaryv1.MediaRef {
	if m == nil {
		return nil
	}
	down := shared.DownstreamMediaType(m.MediaType)
	if down == "" {
		return nil
	}
	return &diaryv1.MediaRef{MediaType: down, MediaId: m.MediaId}
}
