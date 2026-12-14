package voice

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 VoiceService 的 handler 层。
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

var _ voicev1connect.VoiceServiceHandler = (*API)(nil)

func (a *API) GetByID(ctx context.Context, req *connect.Request[voicev1.GetByIDRequest]) (*connect.Response[voicev1.GetByIDResponse], error) {
	d, err := a.svc.GetByID(ctx, req.Msg.GetId())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	if d == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("voice 未找到"))
	}
	return connect.NewResponse(&voicev1.GetByIDResponse{Detail: voiceDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[voicev1.ListByIDsRequest]) (*connect.Response[voicev1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ListByIDsResponse{Items: voicesToProto(items)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[voicev1.ListByOrderRequest]) (*connect.Response[voicev1.ListByOrderResponse], error) {
	m := req.Msg
	f := ListFilter{VoiceType: m.GetVoiceType(), SinglesOnly: m.GetSinglesOnly(),
		Scope:  Scope{Studio: m.GetStudio(), NoStudio: m.GetNoStudio(), Season: m.GetSeason()},
		Author: m.GetAuthorName(), TagIDs: m.GetTagIds()}
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(m.GetOrderBy()), f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, scopeErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListBySeries(ctx context.Context, req *connect.Request[voicev1.ListBySeriesRequest]) (*connect.Response[voicev1.ListBySeriesResponse], error) {
	m := req.Msg
	// studio 是 proto3 optional: 给了 (含空串) 才按 (出品方, 系列名) 认, 不给只按名字
	var studio *string
	if m.Studio != nil {
		v := m.GetStudio()
		studio = &v
	}
	p, err := a.svc.ListBySeries(ctx, m.GetSeries(), studio, m.GetTagIds(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ListBySeriesResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByAuthor(ctx context.Context, req *connect.Request[voicev1.ListByAuthorRequest]) (*connect.Response[voicev1.ListByAuthorResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByAuthor(ctx, m.GetAuthor(), m.GetTagIds(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ListByAuthorResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListAuthorOthers(ctx context.Context, req *connect.Request[voicev1.ListAuthorOthersRequest]) (*connect.Response[voicev1.ListAuthorOthersResponse], error) {
	m := req.Msg
	p, err := a.svc.ListAuthorOthers(ctx, m.GetId(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ListAuthorOthersResponse{Page: pageToProto(p), TotalCounts: typeCountsToProto(p.TotalCounts)}), nil
}

func (a *API) ListSeries(ctx context.Context, req *connect.Request[voicev1.ListSeriesRequest]) (*connect.Response[voicev1.ListSeriesResponse], error) {
	m := req.Msg
	list, err := a.svc.ListSeries(ctx, SeriesFilter{VoiceType: m.GetVoiceType(),
		Scope: Scope{Studio: m.GetStudio(), NoStudio: m.GetNoStudio(), Season: m.GetSeason()}, Author: m.GetAuthorName()})
	if err != nil {
		return nil, scopeErr(ctx, err)
	}
	groups := make([]*voicev1.SeriesGroup, 0, len(list.Groups))
	for _, g := range list.Groups {
		groups = append(groups, &voicev1.SeriesGroup{Studio: g.Studio, Season: g.Season, Items: seriesToProto(g.Items)})
	}
	return connect.NewResponse(&voicev1.ListSeriesResponse{Items: seriesToProto(list.Items), Groups: groups}), nil
}

func (a *API) ListStudios(ctx context.Context, _ *connect.Request[voicev1.ListStudiosRequest]) (*connect.Response[voicev1.ListStudiosResponse], error) {
	list, err := a.svc.ListStudios(ctx)
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(studioListToProto(list)), nil
}

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[voicev1.SearchByKeywordRequest]) (*connect.Response[voicev1.SearchByKeywordResponse], error) {
	m := req.Msg
	p, err := a.svc.SearchByKeyword(ctx, m.GetKeyword(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByTags(ctx context.Context, req *connect.Request[voicev1.ListByTagsRequest]) (*connect.Response[voicev1.ListByTagsResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByTags(ctx, m.GetTagIds(), m.GetVoiceType(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[voicev1.ListUsedTagCountsRequest]) (*connect.Response[voicev1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, req.Msg.GetVoiceType(), int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(ctx, err)
	}
	items := make([]*voicev1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &voicev1.TagCount{TagId: r.TagID, Count: int32(r.Count)})
	}
	return connect.NewResponse(&voicev1.ListUsedTagCountsResponse{Items: items}), nil
}

func (a *API) Shuffle(ctx context.Context, req *connect.Request[voicev1.ShuffleRequest]) (*connect.Response[voicev1.ShuffleResponse], error) {
	m := req.Msg
	p, err := a.svc.Shuffle(ctx, ShuffleQuery{VoiceType: m.GetVoiceType(), Seed: m.Seed, Cursor: m.GetCursor(), Limit: int(m.GetLimit())})
	if err != nil {
		if errors.Is(err, ErrInvalidShuffle) {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
		return nil, internalErr(ctx, err)
	}
	return connect.NewResponse(&voicev1.ShuffleResponse{Items: voicesToProto(p.Items), NextCursor: p.NextCursor, Seed: p.Seed}), nil
}

// ListCatalog 一类的全部各集的筛选素材 (library 的组合筛选用)。
func (a *API) ListCatalog(ctx context.Context, req *connect.Request[voicev1.ListCatalogRequest]) (*connect.Response[voicev1.ListCatalogResponse], error) {
	cat, err := a.svc.ListCatalog(ctx, req.Msg.GetVoiceType())
	if err != nil {
		if errors.Is(err, ErrCatalogVoiceType) {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
		return nil, internalErr(ctx, err)
	}
	items := make([]*voicev1.CatalogEntry, 0, len(cat.Entries))
	for _, e := range cat.Entries {
		ce := &voicev1.CatalogEntry{Id: e.ID, DurationSec: e.DurationSec, Authors: e.Authors, TagIds: e.TagIDs, InSeries: e.InSeries}
		if e.CreatedUnix > 0 {
			ce.CreatedAt = timestamppb.New(time.Unix(e.CreatedUnix, 0))
		}
		items = append(items, ce)
	}
	series := make([]*voicev1.CatalogSeries, 0, len(cat.Series))
	for _, g := range cat.Series {
		series = append(series, &voicev1.CatalogSeries{Name: g.Name, Studio: g.Studio, Author: g.Author, EpisodeIds: g.EpisodeIDs})
	}
	return connect.NewResponse(&voicev1.ListCatalogResponse{Items: items, Series: series}), nil
}

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

// scopeErr 筛选不合法 → InvalidArgument, 其余 → Internal。
func scopeErr(ctx context.Context, err error) error {
	if errors.Is(err, ErrInvalidScope) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return internalErr(ctx, err)
}

// ============ 维度统计 ============

func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[voicev1.ListFacetStatsRequest]) (*connect.Response[voicev1.ListFacetStatsResponse], error) {
	m := req.Msg
	order, err := shared.FacetOrderFromProto(m.GetOrder())
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()), m.GetVoiceType(), order)
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&voicev1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

func (a *API) GetFacetSummary(ctx context.Context, req *connect.Request[voicev1.GetFacetSummaryRequest]) (*connect.Response[voicev1.GetFacetSummaryResponse], error) {
	sum, err := a.svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimFromProto(req.Msg.GetDim()), Value: req.Msg.GetValue(), TagIDs: req.Msg.GetTagIds()})
	if err != nil {
		return nil, shared.FacetRPCError(ctx, err, internalErr)
	}
	return connect.NewResponse(&voicev1.GetFacetSummaryResponse{Summary: shared.FacetSummaryToProto(sum)}), nil
}
