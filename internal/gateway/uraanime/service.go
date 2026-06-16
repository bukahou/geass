// service.go: uraanime BFF 编排层。query 分发: tag > year > order(默认 release)。
package uraanime

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	uraanimev1 "github.com/bukahou/geass-v3/gen/media/uraanime/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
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

// ListUsedTags 取 uraanime 在用题材标签 (去重, 带名字)。编排 uraanime.ListUsedTagIDs → tag.ListByIDs。
func (s *Service) ListUsedTags(ctx context.Context) ([]*tagv1.Tag, error) {
	idsResp, err := s.media.UraAnime.ListUsedTagIDs(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListUsedTagIDsRequest{}))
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

func (s *Service) List(ctx context.Context, params api.ListUraAnimeParams) (*uraanimev1.Page, error) {
	p, ps := resolvePage(params.Page, params.PageSize)
	switch {
	case nonEmpty(params.Tag):
		tagIDs, err := parseTagIDs(*params.Tag)
		if err != nil {
			return nil, err
		}
		resp, err := s.media.UraAnime.ListByTags(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByTagsRequest{TagIds: tagIDs, Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	case nonEmpty(params.Year):
		resp, err := s.media.UraAnime.ListByYear(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByYearRequest{Year: *params.Year, Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	default:
		resp, err := s.media.UraAnime.ListByOrder(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListByOrderRequest{OrderBy: orderFieldOf(params.Order), Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	}
}

func (s *Service) Search(ctx context.Context, keyword string, page, pageSize *int32) (*uraanimev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.UraAnime.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &uraanimev1.SearchByKeywordRequest{Keyword: keyword, Page: p, PageSize: ps}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) GetDetail(ctx context.Context, id int64) (*uraanimev1.UraAnimeDetail, error) {
	resp, err := s.media.UraAnime.GetByID(ctx, client.NewMediaRequest(ctx, &uraanimev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.UraAnime.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &uraanimev1.IncrementViewCountRequest{Id: id}))
	return err
}

// orderFieldOf 比较 enum 字符串值, 默认 release。
func orderFieldOf(order *api.ListUraAnimeParamsOrder) uraanimev1.OrderField {
	o := "release"
	if order != nil && *order != "" {
		o = string(*order)
	}
	switch o {
	case "view":
		return uraanimev1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return uraanimev1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	default:
		return uraanimev1.OrderField_ORDER_FIELD_RELEASE_DATE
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

func nonEmpty(s *string) bool { return s != nil && *s != "" }

func parseTagIDs(s string) ([]int64, error) {
	parts := strings.Split(s, ",")
	ids := make([]int64, 0, len(parts))
	for _, raw := range parts {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("tag 参数非法: %q 不是数字", raw))
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("tag 参数为空"))
	}
	return ids, nil
}
