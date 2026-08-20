// service.go: movie BFF 编排层。每端点对一个下游 RPC (无优先级路由)。
package movie

import (
	"context"
	"log/slog"

	moviev1 "github.com/bukahou/geass-v3/gen/media/movie/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Service struct {
	media  *client.MediaClients
	logger *slog.Logger
}

func NewService(media *client.MediaClients, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{media: media, logger: logger}
}

// Ranking 既是排序也是默认列表 (前端 sort 恒有值, 故不单设 list 端点)。
func (s *Service) Ranking(ctx context.Context, order *string, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.ListByOrder(ctx, client.NewMediaRequest(ctx, &moviev1.ListByOrderRequest{
		OrderBy: orderFieldOf(order), Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.ListByTags(ctx, client.NewMediaRequest(ctx, &moviev1.ListByTagsRequest{
		TagIds: tagIDs, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListByDirector(ctx context.Context, director string, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.ListByDirector(ctx, client.NewMediaRequest(ctx, &moviev1.ListByDirectorRequest{
		Director: director, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListByActor(ctx context.Context, actor string, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.ListByActor(ctx, client.NewMediaRequest(ctx, &moviev1.ListByActorRequest{
		Actor: actor, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListByCountry(ctx context.Context, country string, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.ListByCountry(ctx, client.NewMediaRequest(ctx, &moviev1.ListByCountryRequest{
		Country: country, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListByYear(ctx context.Context, year string, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.ListByYear(ctx, client.NewMediaRequest(ctx, &moviev1.ListByYearRequest{
		Year: year, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) Search(ctx context.Context, keyword string, page, pageSize *int32) (*moviev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Movie.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &moviev1.SearchByKeywordRequest{
		Keyword: keyword, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) GetDetail(ctx context.Context, id int64) (*moviev1.MovieDetail, error) {
	resp, err := s.media.Movie.GetByID(ctx, client.NewMediaRequest(ctx, &moviev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.Movie.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &moviev1.IncrementViewCountRequest{Id: id}))
	return err
}

// ListUsedTags 取电影在用类型标签 (去重, 带名字)。
// 这是本模块唯一需要【聚合两个下游】的端点: movie 只存 tag_id, 名字在 tag 服务 ——
// 由网关拼成 {id,name} 喂前端 (CLAUDE.md #11: 前端不自己解析 id→name)。
func (s *Service) ListUsedTags(ctx context.Context) ([]*tagv1.Tag, error) {
	idsResp, err := s.media.Movie.ListUsedTagIDs(ctx, client.NewMediaRequest(ctx, &moviev1.ListUsedTagIDsRequest{}))
	if err != nil {
		return nil, err
	}
	ids := idsResp.Msg.TagIds
	if len(ids) == 0 {
		return []*tagv1.Tag{}, nil
	}
	tagsResp, err := s.media.Tag.ListByIDs(ctx, client.NewMediaRequest(ctx, &tagv1.ListByIDsRequest{Ids: ids}))
	if err != nil {
		return nil, err
	}
	return tagsResp.Msg.Items, nil
}

// 以下四个 used-* 单次下游直返 (后端已 split 去重排序)。

func (s *Service) ListUsedDirectors(ctx context.Context) ([]string, error) {
	resp, err := s.media.Movie.ListUsedDirectors(ctx, client.NewMediaRequest(ctx, &moviev1.ListUsedDirectorsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Directors, nil
}

func (s *Service) ListUsedActors(ctx context.Context) ([]string, error) {
	resp, err := s.media.Movie.ListUsedActors(ctx, client.NewMediaRequest(ctx, &moviev1.ListUsedActorsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Actors, nil
}

func (s *Service) ListUsedCountries(ctx context.Context) ([]string, error) {
	resp, err := s.media.Movie.ListUsedCountries(ctx, client.NewMediaRequest(ctx, &moviev1.ListUsedCountriesRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Countries, nil
}

func (s *Service) ListUsedYears(ctx context.Context) ([]string, error) {
	resp, err := s.media.Movie.ListUsedYears(ctx, client.NewMediaRequest(ctx, &moviev1.ListUsedYearsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Years, nil
}

// orderFieldOf: 默认 release (上映日期倒序 = 电影的天然序)。
func orderFieldOf(order *string) moviev1.OrderField {
	o := "release"
	if order != nil && *order != "" {
		o = *order
	}
	switch o {
	case "view":
		return moviev1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return moviev1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	case "rating":
		return moviev1.OrderField_ORDER_FIELD_RATING
	default:
		return moviev1.OrderField_ORDER_FIELD_RELEASE_DATE
	}
}

func resolvePage(page, pageSize *int32) (int32, int32) {
	p := int32(1)
	if page != nil && *page > 0 {
		p = *page
	}
	ps := int32(20)
	if pageSize != nil && *pageSize > 0 {
		ps = *pageSize
	}
	return p, ps
}
