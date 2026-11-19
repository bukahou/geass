package history

import (
	"context"
	"errors"
	"fmt"
	"github.com/bukahou/geass/pkg/typefilter"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/binuuid"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
)

// MetadataKeyUserID 是 gateway 注入的 user_id metadata 字段名。
// 与网关注入时用的键一致, Connect-RPC 走 HTTP header 透传。
const MetadataKeyUserID = "x-user-id"

// API 是 HistoryService 的 gRPC handler 层 (实现 historyv1connect.HistoryServiceHandler)。
//
// 关键设计:
//   - user_id 从 metadata (HTTP header `x-user-id`) 取, 不在请求体
//   - 所有 mediaType (除 List 留空) 必须在白名单 (anime / av / ura_anime / drama)
//   - ErrHistoryNotFound → connect.CodeNotFound
//   - DB 错误 → connect.CodeInternal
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

	page, err := a.svc.List(ctx, userID, ListFilter{MediaTypes: filter.Types, UnfinishedOnly: req.Msg.GetUnfinishedOnly()},
		int(req.Msg.GetPage()), int(req.Msg.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&historyv1.ListResponse{Page: pageToProto(page)})
	return resp, nil
}

func (a *API) GetProgress(ctx context.Context, req *connect.Request[historyv1.GetProgressRequest]) (*connect.Response[historyv1.GetProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	mediaType := req.Msg.GetMediaType()
	if !IsValidMediaType(mediaType) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mediaType))
	}

	view, err := a.svc.GetProgress(ctx, userID, mediaType, req.Msg.GetMediaId())
	if errors.Is(err, ErrHistoryNotFound) {
		return nil, notFound("history")
	}
	if err != nil {
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&historyv1.GetProgressResponse{Item: historyViewToProto(view)})
	return resp, nil
}

func (a *API) GetAnimeEpisodeProgress(ctx context.Context, req *connect.Request[historyv1.GetAnimeEpisodeProgressRequest]) (*connect.Response[historyv1.GetAnimeEpisodeProgressResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}

	view, err := a.svc.GetAnimeEpisodeProgress(ctx, userID, req.Msg.GetAnimeId(), req.Msg.GetEpisode())
	if errors.Is(err, ErrHistoryNotFound) {
		return nil, notFound("history")
	}
	if err != nil {
		return nil, internalErr(err)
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
		return nil, internalErr(err)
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
		return nil, internalErr(err)
	}

	resp := connect.NewResponse(&historyv1.UpdateProgressResponse{
		ProgressPercent: result.ProgressPercent,
		IsCompleted:     result.IsCompleted,
	})
	return resp, nil
}

// 注: Delete / Clear 暂不开放, proto 不暴露这两个 RPC

// ============ Metadata 提取 ============

// extractUserID 从 Connect 请求 header 取 x-user-id。
// gateway middleware 解析 JWT 后注入此 header, history service trust 该值。
func extractUserID(req connect.AnyRequest) (binuuid.ID, error) {
	raw := req.Header().Get(MetadataKeyUserID)
	if raw == "" {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New("缺少 "+MetadataKeyUserID+" header (gateway 应注入)"))
	}

	// ⚠️ 值是 UUID 的【字符串形式】—— 存储层用 BINARY(16) 是存储层的决定,
	// 不外泄到服务间契约 (见 cross-exam D2 裁决)。
	userID, err := binuuid.Parse(raw)
	if err != nil {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			fmt.Errorf("%s 不是合法 UUID: %s", MetadataKeyUserID, raw))
	}
	// ⛔ 零值 UUID 不属于任何人 —— 与 binuuid.Value 拒绝写入零值同一条理由。
	if userID.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New(MetadataKeyUserID+" 是零值 UUID"))
	}
	return userID, nil
}

// ============ 错误辅助 ============

// errMediaIDRequired 写入口的作品 id 缺失 (落成 0) 或为负 —— ⛔ 不按零值写进库。
var errMediaIDRequired = errors.New("mediaId 必须为正整数")

func internalErr(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}

func notFound(resource string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(resource+" 未找到"))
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
		return nil, internalErr(err)
	}
	out := make([]*historyv1.DiaryDay, 0, len(days))
	for _, d := range days {
		entries := make([]*historyv1.DiaryEntry, 0, len(d.Entries))
		for _, e := range d.Entries {
			entries = append(entries, &historyv1.DiaryEntry{
				MediaType: e.MediaType, MediaId: e.MediaID,
				EpisodeFrom: e.EpisodeFrom, EpisodeTo: e.EpisodeTo,
				Seconds: int32(e.Seconds), MediaInfo: mediaInfoToProto(e.Info),
				StartedAt: e.StartedAt,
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
		return nil, internalErr(err)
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
