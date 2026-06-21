// service.go: av BFF 编排层。query 分发: tag > actress > year > order(默认 release)。
package av

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass-v3/gen/media/av/v1"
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

// ListUsedTags 取 av 在用题材标签 (去重, 带名字)。编排 av.ListUsedTagIDs → tag.ListByIDs。
func (s *Service) ListUsedTags(ctx context.Context) ([]*tagv1.Tag, error) {
	idsResp, err := s.media.Av.ListUsedTagIDs(ctx, client.NewMediaRequest(ctx, &avv1.ListUsedTagIDsRequest{}))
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

// ListActresses 取 av 演员列表 (去重)。单次下游, 直接返回。
func (s *Service) ListActresses(ctx context.Context) ([]string, error) {
	resp, err := s.media.Av.ListActresses(ctx, client.NewMediaRequest(ctx, &avv1.ListActressesRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Actresses, nil
}

func (s *Service) ListAv(ctx context.Context, params api.ListAvParams) (*avv1.Page, error) {
	p, ps := resolvePage(params.Page, params.PageSize)
	switch {
	case nonEmpty(params.Tag):
		tagIDs, err := parseTagIDs(*params.Tag)
		if err != nil {
			return nil, err
		}
		resp, err := s.media.Av.ListByTags(ctx, client.NewMediaRequest(ctx, &avv1.ListByTagsRequest{TagIds: tagIDs, Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	case nonEmpty(params.Actress):
		resp, err := s.media.Av.ListByActress(ctx, client.NewMediaRequest(ctx, &avv1.ListByActressRequest{Actress: *params.Actress, Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	case nonEmpty(params.Year):
		resp, err := s.media.Av.ListByYear(ctx, client.NewMediaRequest(ctx, &avv1.ListByYearRequest{Year: *params.Year, Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	default:
		resp, err := s.media.Av.ListByOrder(ctx, client.NewMediaRequest(ctx, &avv1.ListByOrderRequest{OrderBy: orderFieldOf(params.Order), Page: p, PageSize: ps}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	}
}

func (s *Service) SearchAv(ctx context.Context, keyword string, page, pageSize *int32) (*avv1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Av.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &avv1.SearchByKeywordRequest{Keyword: keyword, Page: p, PageSize: ps}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) GetAv(ctx context.Context, id int64) (*avv1.AVDetail, error) {
	resp, err := s.media.Av.GetByID(ctx, client.NewMediaRequest(ctx, &avv1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.Av.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &avv1.IncrementViewCountRequest{Id: id}))
	return err
}

// Query 重构后统一筛选入口: 可组合 body 1:1 转下游 av.Query, 无优先级路由。
func (s *Service) Query(ctx context.Context, in *api.AvQueryInput) (*avv1.Page, error) {
	if in == nil {
		in = &api.AvQueryInput{}
	}
	p, ps := resolvePage(in.Page, in.PageSize)
	req := &avv1.QueryRequest{Page: p, PageSize: ps}
	if in.TagIds != nil {
		req.TagIds = *in.TagIds
	}
	if in.Actress != nil {
		req.Actress = *in.Actress
	}
	if in.Maker != nil {
		req.Maker = *in.Maker
	}
	if in.Year != nil {
		req.Year = *in.Year
	}
	if in.Keyword != nil {
		req.Keyword = *in.Keyword
	}
	if in.Order != nil {
		req.OrderBy = avOrderFromStr(string(*in.Order))
	}
	resp, err := s.media.Av.Query(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListUsedMakers(ctx context.Context) ([]string, error) {
	resp, err := s.media.Av.ListUsedMakers(ctx, client.NewMediaRequest(ctx, &avv1.ListUsedMakersRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Makers, nil
}

func (s *Service) ListUsedYears(ctx context.Context) ([]string, error) {
	resp, err := s.media.Av.ListUsedYears(ctx, client.NewMediaRequest(ctx, &avv1.ListUsedYearsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Years, nil
}

// avOrderFromStr 字符串 → 下游 OrderField (默认 release)。
func avOrderFromStr(s string) avv1.OrderField {
	switch s {
	case "view":
		return avv1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return avv1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	default:
		return avv1.OrderField_ORDER_FIELD_RELEASE_DATE
	}
}

// orderFieldOf 比较 enum 字符串值 (生成常量名会随重生成 flip-flop), 默认 release。
func orderFieldOf(order *api.ListAvParamsOrder) avv1.OrderField {
	o := "release"
	if order != nil && *order != "" {
		o = string(*order)
	}
	switch o {
	case "view":
		return avv1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return avv1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	default:
		return avv1.OrderField_ORDER_FIELD_RELEASE_DATE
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
