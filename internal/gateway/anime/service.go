// service.go 是 anime BFF 的编排层 (三层的 service)。
//
// 职责: 把"对外一个 REST 端点"翻译成"对内一个或多个下游 RPC"——
//   - ListAnime 按 query 分发到 6 个下游 RPC 之一 (核心编排逻辑在此)
//   - 其余端点 1:1 转调
//   - 未来 history/favorite 复制样板时, 这层接住"并发调多个 media RPC 再拼装"
//
// 注意边界: 这层做的是"流量编排" (分发/聚合), 不是"业务规则"。
// 业务规则 (什么是合法 anime / 怎么算热度) 在 media 服务, 不在 gateway。
// 这层返回下游 proto 原始结果, 由 handler 调 mapper 转对外 DTO (防腐留在 api 层)。
package anime

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	api "github.com/bukahou/geass/gen/openapi"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/shared"
)

// Service 编排 anime BFF 对下游 media 的调用。
type Service struct {
	media *client.MediaClients
}

// NewService 构造 anime 编排层。
func NewService(media *client.MediaClients) *Service {
	return &Service{media: media}
}

// GetDetail 取详情 (主体 + 集 + tagIds), 一次拿全。
func (s *Service) GetDetail(ctx context.Context, id int64) (*animev1.AnimeDetail, error) {
	resp, err := s.media.Anime.GetByID(ctx, client.NewMediaRequest(ctx, &animev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

// IncrementView 观看数 +1 (用户点开播放时)。
func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.Anime.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &animev1.IncrementViewCountRequest{Id: id}))
	return err
}

// Query 是重构后的统一筛选入口: 把可组合 body 1:1 转成下游 anime.Query, 无优先级路由。
func (s *Service) Query(ctx context.Context, in *api.AnimeQueryInput) (*animev1.Page, error) {
	if in == nil {
		in = &api.AnimeQueryInput{}
	}
	p, ps := shared.ResolvePage(in.Page, in.PageSize)
	req := &animev1.QueryRequest{Page: p, PageSize: ps}
	if in.TagIds != nil {
		req.TagIds = *in.TagIds
	}
	if in.Type != nil {
		req.Type = *in.Type
	}
	if in.Studio != nil {
		req.Studio = *in.Studio
	}
	if in.Season != nil {
		req.Season = *in.Season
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
		req.OrderBy = orderFieldOf(string(*in.Order))
	}
	resp, err := s.media.Anime.Query(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListUsedYears(ctx context.Context) ([]string, error) {
	resp, err := s.media.Anime.ListUsedYears(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedYearsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Years, nil
}

// ListUsedTags 取 anime 在用标签 (去重, 带名字)。
// 编排两次下游 (串行, 第二次依赖第一次的 id):
//
//	① anime.ListUsedTagIDs → 在用 tag_id (去重)
//	② tag.ListByIDs(ids)   → 换成 {id, name, tagType}
func (s *Service) ListUsedTags(ctx context.Context) ([]*tagv1.Tag, error) {
	idsResp, err := s.media.Anime.ListUsedTagIDs(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedTagIDsRequest{}))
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

// ===== 内部工具 =====

// orderFieldOf 把对外排序维度映射成下游 OrderField 枚举。
// by 用 string 而非生成的 params 枚举类型 —— 旧 /api-old 端点删除后那些类型不复存在,
// 而排序维度的取值 (view/favorite/release/rating) 本就是跨端点共用的稳定字面量。
func orderFieldOf(by string) animev1.OrderField {
	// 比较 enum 字符串值 (而非生成常量名, 后者会随重生成 flip-flop)
	switch by {
	case "view":
		return animev1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return animev1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	case "release":
		return animev1.OrderField_ORDER_FIELD_RELEASE_DATE
	case "rating":
		return animev1.OrderField_ORDER_FIELD_RATING
	default:
		return animev1.OrderField_ORDER_FIELD_UNSPECIFIED
	}
}

// nonEmpty 判断指针字符串非 nil 且非空。
func nonEmpty(s *string) bool { return s != nil && *s != "" }

// parseTagIDs 解析 "1,2,3" → []int64。非法返回 connect InvalidArgument (由上层映射 400)。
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
