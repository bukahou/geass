// handler.go: movie BFF 的 api 层 (全 POST, 从 request.Body 取参数)。
package movie

import (
	"context"
	"log/slog"

	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(media *client.MediaClients, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: NewService(media, logger), logger: logger}
}

// ============ 列表 / 排序 ============

func (h *Handler) RankMovie(ctx context.Context, request api.RankMovieRequestObject) (api.RankMovieResponseObject, error) {
	var order *string
	var page, pageSize *int32
	if request.Body != nil {
		if request.Body.Order != nil {
			o := string(*request.Body.Order)
			order = &o
		}
		page, pageSize = request.Body.Page, request.Body.PageSize
	}
	p, err := h.svc.Ranking(ctx, order, page, pageSize)
	if err != nil {
		return nil, err
	}
	return api.RankMovie200JSONResponse(toMoviePageDTO(p)), nil
}

// ============ 筛选 ============

func (h *Handler) ListMovieByTags(ctx context.Context, request api.ListMovieByTagsRequestObject) (api.ListMovieByTagsResponseObject, error) {
	p, err := h.svc.ListByTags(ctx, request.Body.TagIds, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListMovieByTags200JSONResponse(toMoviePageDTO(p)), nil
}

func (h *Handler) ListMovieByDirector(ctx context.Context, request api.ListMovieByDirectorRequestObject) (api.ListMovieByDirectorResponseObject, error) {
	p, err := h.svc.ListByDirector(ctx, request.Body.Director, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListMovieByDirector200JSONResponse(toMoviePageDTO(p)), nil
}

func (h *Handler) ListMovieByActor(ctx context.Context, request api.ListMovieByActorRequestObject) (api.ListMovieByActorResponseObject, error) {
	p, err := h.svc.ListByActor(ctx, request.Body.Actor, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListMovieByActor200JSONResponse(toMoviePageDTO(p)), nil
}

func (h *Handler) ListMovieByCountry(ctx context.Context, request api.ListMovieByCountryRequestObject) (api.ListMovieByCountryResponseObject, error) {
	p, err := h.svc.ListByCountry(ctx, request.Body.Country, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListMovieByCountry200JSONResponse(toMoviePageDTO(p)), nil
}

func (h *Handler) ListMovieByYear(ctx context.Context, request api.ListMovieByYearRequestObject) (api.ListMovieByYearResponseObject, error) {
	p, err := h.svc.ListByYear(ctx, request.Body.Year, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.ListMovieByYear200JSONResponse(toMoviePageDTO(p)), nil
}

func (h *Handler) SearchMovie(ctx context.Context, request api.SearchMovieRequestObject) (api.SearchMovieResponseObject, error) {
	p, err := h.svc.Search(ctx, request.Body.Keyword, request.Body.Page, request.Body.PageSize)
	if err != nil {
		return nil, err
	}
	return api.SearchMovie200JSONResponse(toMoviePageDTO(p)), nil
}

// ============ 筛选维度 (在用值) ============

func (h *Handler) ListMovieUsedTags(ctx context.Context, _ api.ListMovieUsedTagsRequestObject) (api.ListMovieUsedTagsResponseObject, error) {
	tags, err := h.svc.ListUsedTags(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListMovieUsedTags200JSONResponse(toTagDTOs(tags)), nil
}

func (h *Handler) ListMovieUsedDirectors(ctx context.Context, _ api.ListMovieUsedDirectorsRequestObject) (api.ListMovieUsedDirectorsResponseObject, error) {
	names, err := h.svc.ListUsedDirectors(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListMovieUsedDirectors200JSONResponse(names), nil
}

func (h *Handler) ListMovieUsedActors(ctx context.Context, _ api.ListMovieUsedActorsRequestObject) (api.ListMovieUsedActorsResponseObject, error) {
	names, err := h.svc.ListUsedActors(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListMovieUsedActors200JSONResponse(names), nil
}

func (h *Handler) ListMovieUsedCountries(ctx context.Context, _ api.ListMovieUsedCountriesRequestObject) (api.ListMovieUsedCountriesResponseObject, error) {
	names, err := h.svc.ListUsedCountries(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListMovieUsedCountries200JSONResponse(names), nil
}

func (h *Handler) ListMovieUsedYears(ctx context.Context, _ api.ListMovieUsedYearsRequestObject) (api.ListMovieUsedYearsResponseObject, error) {
	years, err := h.svc.ListUsedYears(ctx)
	if err != nil {
		return nil, err
	}
	return api.ListMovieUsedYears200JSONResponse(years), nil
}

// ============ 详情 / 统计 ============

func (h *Handler) GetMovieDetail(ctx context.Context, request api.GetMovieDetailRequestObject) (api.GetMovieDetailResponseObject, error) {
	d, err := h.svc.GetDetail(ctx, request.Body.Id)
	if err != nil {
		return nil, err
	}
	return api.GetMovieDetail200JSONResponse(toMovieDetailDTO(d)), nil
}

func (h *Handler) IncrementMovieView(ctx context.Context, request api.IncrementMovieViewRequestObject) (api.IncrementMovieViewResponseObject, error) {
	if err := h.svc.IncrementView(ctx, request.Body.Id); err != nil {
		return nil, err
	}
	return api.IncrementMovieView204Response{}, nil
}
