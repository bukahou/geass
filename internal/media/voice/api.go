package voice

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	"github.com/bukahou/geass/internal/media/shared"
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
		return nil, internalErr(err)
	}
	if d == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("voice 未找到"))
	}
	return connect.NewResponse(&voicev1.GetByIDResponse{Detail: voiceDetailToProto(d)}), nil
}

func (a *API) ListByIDs(ctx context.Context, req *connect.Request[voicev1.ListByIDsRequest]) (*connect.Response[voicev1.ListByIDsResponse], error) {
	items, err := a.svc.ListByIDs(ctx, req.Msg.GetIds())
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.ListByIDsResponse{Items: voicesToProto(items)}), nil
}

func (a *API) ListByOrder(ctx context.Context, req *connect.Request[voicev1.ListByOrderRequest]) (*connect.Response[voicev1.ListByOrderResponse], error) {
	m := req.Msg
	f := ListFilter{VoiceType: m.GetVoiceType(), SinglesOnly: m.GetSinglesOnly(), Author: m.GetAuthor()}
	p, err := a.svc.ListByOrder(ctx, orderFieldFromProto(m.GetOrderBy()), f, int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.ListByOrderResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListBySeries(ctx context.Context, req *connect.Request[voicev1.ListBySeriesRequest]) (*connect.Response[voicev1.ListBySeriesResponse], error) {
	m := req.Msg
	p, err := a.svc.ListBySeries(ctx, m.GetSeries(), m.GetTagIds(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.ListBySeriesResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByAuthor(ctx context.Context, req *connect.Request[voicev1.ListByAuthorRequest]) (*connect.Response[voicev1.ListByAuthorResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByAuthor(ctx, m.GetAuthor(), m.GetTagIds(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.ListByAuthorResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListAuthorOthers(ctx context.Context, req *connect.Request[voicev1.ListAuthorOthersRequest]) (*connect.Response[voicev1.ListAuthorOthersResponse], error) {
	m := req.Msg
	p, err := a.svc.ListAuthorOthers(ctx, m.GetId(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.ListAuthorOthersResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListSeries(ctx context.Context, req *connect.Request[voicev1.ListSeriesRequest]) (*connect.Response[voicev1.ListSeriesResponse], error) {
	items, err := a.svc.ListSeries(ctx, req.Msg.GetVoiceType(), req.Msg.GetAuthor())
	if err != nil {
		return nil, internalErr(err)
	}
	out := make([]*voicev1.SeriesSummary, 0, len(items))
	for _, x := range items {
		out = append(out, &voicev1.SeriesSummary{
			Series: x.Series, Author: x.Author, EpisodeCount: int32(x.EpisodeCount),
			TotalDurationSec: int32(x.TotalDurationSec), FirstEpisodeId: x.FirstEpisodeID,
		})
	}
	return connect.NewResponse(&voicev1.ListSeriesResponse{Items: out}), nil
}

func (a *API) SearchByKeyword(ctx context.Context, req *connect.Request[voicev1.SearchByKeywordRequest]) (*connect.Response[voicev1.SearchByKeywordResponse], error) {
	m := req.Msg
	p, err := a.svc.SearchByKeyword(ctx, m.GetKeyword(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.SearchByKeywordResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListByTags(ctx context.Context, req *connect.Request[voicev1.ListByTagsRequest]) (*connect.Response[voicev1.ListByTagsResponse], error) {
	m := req.Msg
	p, err := a.svc.ListByTags(ctx, m.GetTagIds(), m.GetVoiceType(), int(m.GetPage()), int(m.GetPageSize()))
	if err != nil {
		return nil, internalErr(err)
	}
	return connect.NewResponse(&voicev1.ListByTagsResponse{Page: pageToProto(p)}), nil
}

func (a *API) ListUsedTagCounts(ctx context.Context, req *connect.Request[voicev1.ListUsedTagCountsRequest]) (*connect.Response[voicev1.ListUsedTagCountsResponse], error) {
	rows, err := a.svc.ListUsedTagCounts(ctx, req.Msg.GetVoiceType(), int(req.Msg.GetLimit()))
	if err != nil {
		return nil, internalErr(err)
	}
	items := make([]*voicev1.TagCount, 0, len(rows))
	for _, r := range rows {
		items = append(items, &voicev1.TagCount{TagId: r.TagID, Count: int32(r.Count)})
	}
	return connect.NewResponse(&voicev1.ListUsedTagCountsResponse{Items: items}), nil
}

func internalErr(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

// ============ 维度统计 ============

func (a *API) ListFacetStats(ctx context.Context, req *connect.Request[voicev1.ListFacetStatsRequest]) (*connect.Response[voicev1.ListFacetStatsResponse], error) {
	m := req.Msg
	stats, err := a.svc.ListFacetStats(ctx, shared.DimFromProto(m.GetDim()), m.GetKeyword(), int(m.GetLimit()))
	if err != nil {
		return nil, shared.FacetRPCError(err, internalErr)
	}
	return connect.NewResponse(&voicev1.ListFacetStatsResponse{Items: shared.FacetStatsToProto(stats)}), nil
}

func (a *API) GetFacetSummary(ctx context.Context, req *connect.Request[voicev1.GetFacetSummaryRequest]) (*connect.Response[voicev1.GetFacetSummaryResponse], error) {
	sum, err := a.svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimFromProto(req.Msg.GetDim()), Value: req.Msg.GetValue(), TagIDs: req.Msg.GetTagIds()})
	if err != nil {
		return nil, shared.FacetRPCError(err, internalErr)
	}
	return connect.NewResponse(&voicev1.GetFacetSummaryResponse{Summary: shared.FacetSummaryToProto(sum)}), nil
}
