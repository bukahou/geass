package history

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/bukahou/geass/pkg/identity"
	"github.com/bukahou/geass/pkg/rpcerror"
	"github.com/bukahou/geass/pkg/typefilter"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/binuuid"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
// 与网关注入时用的键一致, Connect-RPC 走 HTTP header 透传。
const MetadataKeyUserID = identity.HeaderUserID

// API 是 HistoryService 的 gRPC handler 层 (实现 historyv1connect.HistoryServiceHandler)。
//
// 关键设计:
//   - user_id 从 metadata (HTTP header `x-user-id`) 取, 不在请求体
//   - 写入口的 mediaType 必须在白名单 (见 model.go 的 validMediaTypes), 否则 InvalidArgument
//   - 查进度: 白名单外的类型回 trackable=false、没有记录回 item 缺失 —— 都是成功, ⛔ 不报错
//   - DB 错误 → connect.CodeInternal (请求已取消 / 超时另分, 见 pkg/rpcerror)
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言: API 必须实现完整 HistoryServiceHandler 契约。
var _ historyv1connect.HistoryServiceHandler = (*API)(nil)

// ============ Handler ============

func (a *API) List(ctx context.Context, req *connect.Request[historyv1.ListRequest]) (*connect.Response[historyv1.ListResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	// ⭐ 单个类型 (点名查一类) 或类型集合 (网关按领域传), 归一规则见 pkg/typefilter
	filter, err := typefilter.Resolve(req.Msg.GetMediaType(), req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, invalidArg(fmt.Errorf("%w: %q", err, req.Msg.GetMediaType()))
	}
	if filter.Empty {
		// 给了类型集合但本服务一类都不存 ⇒ 空页, ⛔ 不退化成"全部"
		return connect.NewResponse(&historyv1.ListResponse{Page: pageToProto(&Page{Items: nil, Page: int(req.Msg.GetPage()), PageSize: int(req.Msg.GetPageSize())})}), nil
	}

	page, err := a.svc.List(ctx, userID, ListFilter{MediaTypes: filter.Types, UnfinishedOnly: req.Msg.GetUnfinishedOnly()}, PageRequest{
		Page: int(req.Msg.GetPage()), PageSize: int(req.Msg.GetPageSize()), After: positionFromProto(req.Msg.GetAfter()),
	})
	if errors.Is(err, ErrBadListPosition) {
		return nil, invalidArg(err)
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&historyv1.ListResponse{Page: pageToProto(page), Last: positionToProto(page.Last)})
	return resp, nil
}

func (a *API) GetProgress(ctx context.Context, req *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	// ⭐ 白名单外的类型 = 没有进度, 照实回答而【不报错】(见 proto 的 GetProgressResponse.trackable)。
	// ⛔ 不查库: 不可能有这类记录。
	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return connect.NewResponse(&historyv1.GetProgressResponse{Trackable: false}), nil
	}

	var (
		view     *HistoryView
		episodes []*History
	)
	if req.Msg.GetIncludeEpisodes() {
		view, episodes, err = a.svc.GetProgressWithEpisodes(ctx, userID, mediaType, req.Msg.GetMediaId())
	} else {
		view, err = a.svc.GetProgress(ctx, userID, mediaType, req.Msg.GetMediaId())
	}
	if errors.Is(err, ErrHistoryNotFound) {
		// 没看过是正常结果: item 缺失, ⛔ 不报 NotFound
		return connect.NewResponse(&historyv1.GetProgressResponse{Trackable: true, Resume: resumePointOf(nil)}), nil
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&historyv1.GetProgressResponse{
		Item: historyViewToProto(view), Trackable: true, Episodes: episodeProgressToProto(episodes),
		Resume: resumePointOf(view.History),
	})
	return resp, nil
}

// ListRecordedTypes 会记观看历史的类型 (validMediaTypes)。与人无关, 不需要调用者。
func (a *API) ListRecordedTypes(context.Context, *connect.Request[historyv1.ListRecordedTypesRequest]) (*connect.Response[historyv1.ListRecordedTypesResponse], error) {
	return connect.NewResponse(&historyv1.ListRecordedTypesResponse{MediaTypes: slices.Sorted(maps.Keys(validMediaTypes))}), nil
}

// listProgressMax ListProgressByMedia 一次最多查几部 (契约)。
const listProgressMax = 100

// ListProgressByMedia 几部作品各自的观看状态 (作品页「这一系列」各卷)。
func (a *API) ListProgressByMedia(ctx context.Context, req *connect.Request[historyv1.ListProgressByMediaRequest]) (*connect.Response[historyv1.ListProgressByMediaResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	// 白名单外的类型 = 没有进度, 照实回答而不报错 (同 GetProgress); ⛔ 不查库
	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return connect.NewResponse(&historyv1.ListProgressByMediaResponse{Items: []*historyv1.MediaProgress{}, Trackable: false}), nil
	}
	ids := req.Msg.GetMediaIds()
	if len(ids) > listProgressMax {
		return nil, invalidArg(fmt.Errorf("media_ids 最多 %d 个, 收到 %d 个", listProgressMax, len(ids)))
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, invalidArg(errMediaIDRequired)
		}
	}
	rows, err := a.svc.ListLatestByMedias(ctx, userID, mediaType, ids)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&historyv1.ListProgressByMediaResponse{Items: mediaProgressToProto(rows), Trackable: true}), nil
}

// ListProgressByType 这一类里有记录的全部作品各自的观看状态 (library 的组合筛选用)。
func (a *API) ListProgressByType(ctx context.Context, req *connect.Request[historyv1.ListProgressByTypeRequest]) (*connect.Response[historyv1.ListProgressByTypeResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	// 白名单外的类型 = 没有进度, 照实回答而不报错 (同 ListProgressByMedia); ⛔ 不查库
	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return connect.NewResponse(&historyv1.ListProgressByTypeResponse{Items: []*historyv1.MediaProgress{}, Trackable: false}), nil
	}
	rows, err := a.svc.ListLatestOfType(ctx, userID, mediaType)
	if err != nil {
		if errors.Is(err, ErrTooManyProgress) {
			return nil, connect.NewError(connect.CodeResourceExhausted, err)
		}
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&historyv1.ListProgressByTypeResponse{Items: mediaProgressToProto(rows), Trackable: true}), nil
}

func (a *API) GetAnimeEpisodeProgress(ctx context.Context, req *connect.Request[historyv1.GetAnimeEpisodeProgressRequest]) (*connect.Response[historyv1.GetAnimeEpisodeProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	view, err := a.svc.GetAnimeEpisodeProgress(ctx, userID, req.Msg.GetAnimeId(), req.Msg.GetEpisode())
	if errors.Is(err, ErrHistoryNotFound) {
		// 这一集没看过是正常结果: item 缺失, ⛔ 不报 NotFound
		return connect.NewResponse(&historyv1.GetAnimeEpisodeProgressResponse{}), nil
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&historyv1.GetAnimeEpisodeProgressResponse{Item: historyViewToProto(view)})
	return resp, nil
}

func (a *API) RecordPlay(ctx context.Context, req *connect.Request[historyv1.RecordPlayRequest]) (*connect.Response[historyv1.RecordPlayResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}
	if req.Msg.GetMediaId() <= 0 {
		return nil, invalidArg(errMediaIDRequired)
	}

	if err := a.svc.RecordPlay(ctx, userID, mediaType, req.Msg.GetMediaId(), req.Msg.GetEpisode()); err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&historyv1.RecordPlayResponse{}), nil
}

func (a *API) UpdateProgress(ctx context.Context, req *connect.Request[historyv1.UpdateProgressRequest]) (*connect.Response[historyv1.UpdateProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}
	if req.Msg.GetMediaId() <= 0 {
		return nil, invalidArg(errMediaIDRequired)
	}

	result, err := a.svc.UpdateProgress(ctx, userID, mediaType, req.Msg.GetMediaId(), req.Msg.GetEpisode(),
		req.Msg.GetWatchDuration(), req.Msg.GetTotalDuration())
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	resp := connect.NewResponse(&historyv1.UpdateProgressResponse{
		ProgressPercent: result.ProgressPercent,
		IsCompleted:     result.IsCompleted,
		ResumeSeconds:   &result.ResumeSeconds,
	})
	return resp, nil
}

// 注: Delete / Clear 暂不开放, proto 不暴露这两个 RPC

// ============ Metadata 提取 ============

// extractUserID 取网关注入的调用者 id (解析规则见 pkg/identity)。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	return identity.UserIDFromHeader(req.Header())
}

// ============ 错误辅助 ============

// errMediaIDRequired 写入口的作品 id 缺失 (落成 0) 或为负 —— ⛔ 不按零值写进库。
var errMediaIDRequired = errors.New("mediaId 必须为正整数")

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}

// ---- 日记 ----

// DiaryByMonth 某月按天 × 作品的观看记录。
func (a *API) DiaryByMonth(ctx context.Context, req *connect.Request[historyv1.DiaryByMonthRequest]) (*connect.Response[historyv1.DiaryByMonthResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	// ⭐ 内容领域 (日记只算公开作品, 网关缺省传公开类型集合)
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, invalidArg(err)
	}
	types := filter.Types
	if filter.Empty {
		types = req.Msg.GetMediaTypes() // 一类都不认识: 原样下传, 匹配不到任何记录 (⛔ 不退化成"不过滤")
	}
	days, err := a.svc.DiaryByMonth(ctx, userID, req.Msg.GetMonth(), req.Msg.GetTimezone(), types)
	if err != nil {
		if errors.Is(err, ErrBadMonth) {
			return nil, invalidArg(err)
		}
		return nil, internalErr(ctx, err)
	}
	out := make([]*historyv1.DiaryDay, 0, len(days))
	for _, d := range days {
		entries := make([]*historyv1.DiaryEntry, 0, len(d.Entries))
		for _, e := range d.Entries {
			entries = append(entries, &historyv1.DiaryEntry{
				MediaType: e.MediaType, MediaId: e.MediaID,
				EpisodeFrom: e.EpisodeFrom, EpisodeTo: e.EpisodeTo,
				Seconds: int32(e.Seconds), MediaInfo: mediaInfoToProto(e.Info),
				StartedAt: e.StartedAt, MediaInfoFailed: e.InfoFailed,
			})
		}
		out = append(out, &historyv1.DiaryDay{
			Date: d.Date, Episodes: int32(d.Episodes), Seconds: int32(d.Seconds), Entries: entries,
		})
	}
	return connect.NewResponse(&historyv1.DiaryByMonthResponse{Days: out}), nil
}

// DiarySummary 某月小结 + 每天集数 (热力图)。
func (a *API) DiarySummary(ctx context.Context, req *connect.Request[historyv1.DiarySummaryRequest]) (*connect.Response[historyv1.DiarySummaryResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	// ⭐ 内容领域 (日记只算公开作品, 网关缺省传公开类型集合)
	filter, err := typefilter.Resolve("", req.Msg.GetMediaTypes(), IsValidMediaType)
	if err != nil {
		return nil, invalidArg(err)
	}
	types := filter.Types
	if filter.Empty {
		types = req.Msg.GetMediaTypes() // 一类都不认识: 原样下传, 匹配不到任何记录 (⛔ 不退化成"不过滤")
	}
	v, err := a.svc.DiarySummary(ctx, userID, req.Msg.GetMonth(), req.Msg.GetTimezone(), types)
	if err != nil {
		if errors.Is(err, ErrBadMonth) {
			return nil, invalidArg(err)
		}
		return nil, internalErr(ctx, err)
	}
	days := make([]*historyv1.DayCount, 0, len(v.Days))
	for _, d := range v.Days {
		days = append(days, &historyv1.DayCount{Date: d.Date, Episodes: int32(d.Episodes)})
	}
	return connect.NewResponse(&historyv1.DiarySummaryResponse{
		Month: v.Month, Titles: int32(v.Titles), Episodes: int32(v.Episodes),
		Seconds: int32(v.Seconds), StreakDays: int32(v.StreakDays),
		BusiestDate: v.BusiestDate, BusiestEpisodes: int32(v.BusiestEpisodes), Days: days,
	}), nil
}
