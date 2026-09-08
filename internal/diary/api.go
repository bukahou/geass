package diary

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	diaryv1 "github.com/bukahou/geass/gen/diary/v1"
	"github.com/bukahou/geass/gen/diary/v1/diaryv1connect"
	"github.com/bukahou/geass/pkg/binuuid"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
const MetadataKeyUserID = "x-user-id"

// API 是 DiaryService 的 gRPC handler 层。
//
// 错误映射:
//   - ErrNotFound (含"不属于我") → CodeNotFound
//   - 校验类错误                → CodeInvalidArgument
//   - metadata 缺 user_id       → CodeUnauthenticated
//   - 其余                      → CodeInternal
type API struct{ svc Service }

// NewDiaryAPI 构造 handler 层。
func NewDiaryAPI(svc Service) *API { return &API{svc: svc} }

// 编译期断言: API 必须实现完整契约。
var _ diaryv1connect.DiaryServiceHandler = (*API)(nil)

func (a *API) List(ctx context.Context, req *connect.Request[diaryv1.ListRequest]) (*connect.Response[diaryv1.ListResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	page := int(req.Msg.GetPage())
	size := int(req.Msg.GetPageSize())
	items, total, err := a.svc.List(ctx, userID, req.Msg.GetFromDate(), req.Msg.GetToDate(), page, size)
	if err != nil {
		return nil, mapErr(err)
	}
	if page < 1 {
		page = 1
	}
	return connect.NewResponse(&diaryv1.ListResponse{Page: &diaryv1.Page{
		Items: entriesToProto(items), Total: total,
		Page: int32(page), PageSize: int32(len(items)),
	}}), nil
}

func (a *API) GetByID(ctx context.Context, req *connect.Request[diaryv1.GetByIDRequest]) (*connect.Response[diaryv1.GetByIDResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	e, err := a.svc.Get(ctx, userID, req.Msg.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&diaryv1.GetByIDResponse{Entry: entryToProto(e)}), nil
}

func (a *API) Create(ctx context.Context, req *connect.Request[diaryv1.CreateRequest]) (*connect.Response[diaryv1.CreateResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	e, err := a.svc.Create(ctx, userID, inputOf(
		req.Msg.GetEntryDate(), req.Msg.GetContent(), req.Msg.GetMood(), req.Msg.GetMedia()))
	if err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&diaryv1.CreateResponse{Entry: entryToProto(e)}), nil
}

func (a *API) Update(ctx context.Context, req *connect.Request[diaryv1.UpdateRequest]) (*connect.Response[diaryv1.UpdateResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	// ⚠️ entry_date 不在更新入参里 —— 归属日不可改 (见 service.Update)。
	e, err := a.svc.Update(ctx, userID, req.Msg.GetId(), inputOf(
		"", req.Msg.GetContent(), req.Msg.GetMood(), req.Msg.GetMedia()))
	if err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&diaryv1.UpdateResponse{Entry: entryToProto(e)}), nil
}

func (a *API) Delete(ctx context.Context, req *connect.Request[diaryv1.DeleteRequest]) (*connect.Response[diaryv1.DeleteResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	if err := a.svc.Delete(ctx, userID, req.Msg.GetId()); err != nil {
		return nil, mapErr(err)
	}
	return connect.NewResponse(&diaryv1.DeleteResponse{}), nil
}

// ===== helper =====

func inputOf(date, content string, mood int32, m *diaryv1.MediaRef) Input {
	in := Input{EntryDate: date, Content: content, Mood: int(mood)}
	if m != nil {
		in.MediaType, in.MediaID = m.GetMediaType(), m.GetMediaId()
	}
	return in
}

// mapErr 把业务错误映射成 Connect 错误码。
//
// ⚠️ 未知错误一律 Internal 且【不透出原文】—— DB 报错里可能带表名与 SQL 片段。
func mapErr(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, ErrEmptyContent), errors.Is(err, ErrContentTooLong),
		errors.Is(err, ErrBadMood), errors.Is(err, ErrBadMediaType), errors.Is(err, ErrBadDate):
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return connect.NewError(connect.CodeInternal, errors.New("日记服务内部错误"))
}

func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New("缺少 "+MetadataKeyUserID+" header (gateway 应注入)"))
	}
	userID, err := binuuid.Parse(raw)
	if err != nil {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			fmt.Errorf("%s 不是合法 UUID: %s", MetadataKeyUserID, raw))
	}
	// ⛔ 零值 UUID 不属于任何人 —— 放行它等于让一堆日记归到同一个"无人"账下。
	if userID.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New(MetadataKeyUserID+" 是零值 UUID"))
	}
	return userID, nil
}

func entriesToProto(items []*Entry) []*diaryv1.DiaryEntry {
	out := make([]*diaryv1.DiaryEntry, 0, len(items))
	for _, e := range items {
		out = append(out, entryToProto(e))
	}
	return out
}

func entryToProto(e *Entry) *diaryv1.DiaryEntry {
	if e == nil || e.Diary == nil {
		return nil
	}
	p := &diaryv1.DiaryEntry{
		Id:        e.ID,
		EntryDate: e.EntryDate,
		Content:   e.Content,
		CreatedAt: timestamppb.New(e.CreatedAt),
		UpdatedAt: timestamppb.New(e.UpdatedAt),
	}
	if e.Mood != nil {
		p.Mood = int32(*e.Mood)
	}
	if e.MediaType != nil && e.MediaID != nil {
		p.Media = &diaryv1.MediaRef{MediaType: *e.MediaType, MediaId: *e.MediaID}
	}
	if e.MediaInfo != nil {
		p.MediaInfo = &diaryv1.MediaInfo{
			Id: e.MediaInfo.ID, Title: e.MediaInfo.Title,
			CoverUrl: e.MediaInfo.CoverURL, MediaType: e.MediaInfo.MediaType,
		}
	}
	return p
}
