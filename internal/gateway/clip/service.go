// service.go: clip BFF 编排层。每端点对一个下游 RPC (无优先级路由)。
package clip

import (
	"context"
	"log/slog"

	clipv1 "github.com/bukahou/geass-v3/gen/media/clip/v1"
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

func (s *Service) List(ctx context.Context, page, pageSize *int32) (*clipv1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Clip.ListAll(ctx, client.NewMediaRequest(ctx, &clipv1.ListAllRequest{Page: p, PageSize: ps}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) Ranking(ctx context.Context, order *string, page, pageSize *int32) (*clipv1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Clip.ListByOrder(ctx, client.NewMediaRequest(ctx, &clipv1.ListByOrderRequest{
		OrderBy: orderFieldOf(order), Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize *int32) (*clipv1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Clip.ListByTags(ctx, client.NewMediaRequest(ctx, &clipv1.ListByTagsRequest{
		TagIds: tagIDs, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// ListByActor 单演员精确筛 (FIND_IN_SET, clip 独有)。
func (s *Service) ListByActor(ctx context.Context, actor string, page, pageSize *int32) (*clipv1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Clip.ListByActor(ctx, client.NewMediaRequest(ctx, &clipv1.ListByActorRequest{
		Actor: actor, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) Search(ctx context.Context, keyword string, page, pageSize *int32) (*clipv1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Clip.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &clipv1.SearchByKeywordRequest{
		Keyword: keyword, Page: p, PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) GetDetail(ctx context.Context, id int64) (*clipv1.ClipDetail, error) {
	resp, err := s.media.Clip.GetByID(ctx, client.NewMediaRequest(ctx, &clipv1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.Clip.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &clipv1.IncrementViewCountRequest{Id: id}))
	return err
}

// ListUsedTags 取 clip 在用题材标签 (去重, 带名字)。编排 clip.ListUsedTagIDs → tag.ListByIDs。
func (s *Service) ListUsedTags(ctx context.Context) ([]*tagv1.Tag, error) {
	idsResp, err := s.media.Clip.ListUsedTagIDs(ctx, client.NewMediaRequest(ctx, &clipv1.ListUsedTagIDsRequest{}))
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

// ListUsedActors 取 clip 在用演员名 (去重单名, 后端已 split)。单次下游, 直接返回。
func (s *Service) ListUsedActors(ctx context.Context) ([]string, error) {
	resp, err := s.media.Clip.ListUsedActors(ctx, client.NewMediaRequest(ctx, &clipv1.ListUsedActorsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Actors, nil
}

// orderFieldOf: 默认 release。
func orderFieldOf(order *string) clipv1.OrderField {
	o := "release"
	if order != nil && *order != "" {
		o = *order
	}
	switch o {
	case "view":
		return clipv1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return clipv1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	default:
		return clipv1.OrderField_ORDER_FIELD_RELEASE_DATE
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
