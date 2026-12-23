// service.go: av BFF 编排层。query 分发: tag > actress > year > order(默认 release)。
package av

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	api "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/shared"
)

type Service struct {
	media *client.MediaClients
}

func NewService(media *client.MediaClients) *Service {
	return &Service{media: media}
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
	p, ps := shared.ResolvePage(in.Page, in.PageSize)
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
		if err := shared.CheckKeywordLength(*in.Keyword); err != nil {
			return nil, err
		}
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
func orderFieldOf(order *string) avv1.OrderField {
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
