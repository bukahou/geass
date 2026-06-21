// service.go 是 drama BFF 的编排层。跟 anime/service.go 平行。
//
// 差异 (drama proto 既定): query 分发用 country 替代 anime 的 season+studio;
// ListByFilter 是 country+tags (anime 是 season+tags); 无 ListBySeason。
package drama

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	dramav1 "github.com/bukahou/geass-v3/gen/media/drama/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// Service 编排 drama BFF 对下游 media 的调用。
type Service struct {
	media  *client.MediaClients
	logger *slog.Logger
}

// NewService 构造 drama 编排层。
func NewService(media *client.MediaClients, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{media: media, logger: logger}
}

// GetDetail 取详情 (主体 + 集 + tagIds)。
func (s *Service) GetDetail(ctx context.Context, id int64) (*dramav1.DramaDetail, error) {
	resp, err := s.media.Drama.GetByID(ctx, client.NewMediaRequest(ctx, &dramav1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

// ListUsedTags 取 drama 在用题材标签 (去重, 带名字)。
// 编排两次下游 (串行): drama.ListUsedTagIDs → tag.ListByIDs 换名字。
func (s *Service) ListUsedTags(ctx context.Context) ([]*tagv1.Tag, error) {
	idsResp, err := s.media.Drama.ListUsedTagIDs(ctx, client.NewMediaRequest(ctx, &dramav1.ListUsedTagIDsRequest{}))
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

// ListUsedCountries 取 drama 在用地区 (去重 country code)。单次下游, 直接返回。
func (s *Service) ListUsedCountries(ctx context.Context) ([]string, error) {
	resp, err := s.media.Drama.ListUsedCountries(ctx, client.NewMediaRequest(ctx, &dramav1.ListUsedCountriesRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Countries, nil
}

// Query 重构后统一筛选入口: 可组合 body 1:1 转下游 drama.Query。
func (s *Service) Query(ctx context.Context, in *api.DramaQueryInput) (*dramav1.Page, error) {
	if in == nil {
		in = &api.DramaQueryInput{}
	}
	p, ps := resolvePage(in.Page, in.PageSize)
	req := &dramav1.QueryRequest{Page: p, PageSize: ps}
	if in.TagIds != nil {
		req.TagIds = *in.TagIds
	}
	if in.Type != nil {
		req.Type = *in.Type
	}
	if in.Country != nil {
		req.Country = *in.Country
	}
	if in.Year != nil {
		req.Year = *in.Year
	}
	if in.Keyword != nil {
		req.Keyword = *in.Keyword
	}
	if in.Order != nil {
		req.OrderBy = orderFieldOf(api.RankDramaParamsBy(*in.Order))
	}
	resp, err := s.media.Drama.Query(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

func (s *Service) ListUsedTypes(ctx context.Context) ([]string, error) {
	resp, err := s.media.Drama.ListUsedTypes(ctx, client.NewMediaRequest(ctx, &dramav1.ListUsedTypesRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Types, nil
}

func (s *Service) ListUsedYears(ctx context.Context) ([]string, error) {
	resp, err := s.media.Drama.ListUsedYears(ctx, client.NewMediaRequest(ctx, &dramav1.ListUsedYearsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Years, nil
}

// ListEpisodes 取某剧所有集 (含可播放 URL)。
func (s *Service) ListEpisodes(ctx context.Context, dramaID int64) ([]*dramav1.EpisodeURL, error) {
	resp, err := s.media.Drama.ListEpisodeURLs(ctx, client.NewMediaRequest(ctx, &dramav1.ListEpisodeURLsRequest{DramaId: dramaID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Episodes, nil
}

// GetEpisode 取某剧指定集。
func (s *Service) GetEpisode(ctx context.Context, dramaID int64, num int32) (*dramav1.EpisodeURL, error) {
	resp, err := s.media.Drama.GetEpisodeURL(ctx, client.NewMediaRequest(ctx, &dramav1.GetEpisodeURLRequest{
		DramaId:    dramaID,
		EpisodeNum: num,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Episode, nil
}

// IncrementView 观看数 +1。
func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.Drama.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &dramav1.IncrementViewCountRequest{Id: id}))
	return err
}

// Search 关键词搜索。
func (s *Service) Search(ctx context.Context, keyword string, page, pageSize *int32) (*dramav1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Drama.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &dramav1.SearchByKeywordRequest{
		Keyword:  keyword,
		Page:     p,
		PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// Rank 排行榜, 按 by 维度映射下游 OrderField。
func (s *Service) Rank(ctx context.Context, by api.RankDramaParamsBy, page, pageSize *int32) (*dramav1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Drama.ListByOrder(ctx, client.NewMediaRequest(ctx, &dramav1.ListByOrderRequest{
		OrderBy:  orderFieldOf(by),
		Page:     p,
		PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// List 统一列表端点的核心编排: 按 query 分发到不同下游 RPC。
//
// 互斥优先级 (高→低): tag(+country) > country > type > year > 全部。
func (s *Service) List(ctx context.Context, params api.ListDramaParams) (*dramav1.Page, error) {
	p, ps := resolvePage(params.Page, params.PageSize)

	switch {
	case nonEmpty(params.Tag):
		tagIDs, err := parseTagIDs(*params.Tag)
		if err != nil {
			return nil, err
		}
		// tag + country → ListByFilter; 仅 tag → ListByTags
		if nonEmpty(params.Country) {
			resp, err := s.media.Drama.ListByFilter(ctx, client.NewMediaRequest(ctx, &dramav1.ListByFilterRequest{
				Country:  *params.Country,
				TagIds:   tagIDs,
				Page:     p,
				PageSize: ps,
			}))
			if err != nil {
				return nil, err
			}
			return resp.Msg.Page, nil
		}
		resp, err := s.media.Drama.ListByTags(ctx, client.NewMediaRequest(ctx, &dramav1.ListByTagsRequest{
			TagIds:   tagIDs,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Country):
		resp, err := s.media.Drama.ListByCountry(ctx, client.NewMediaRequest(ctx, &dramav1.ListByCountryRequest{
			Country:  *params.Country,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Type):
		resp, err := s.media.Drama.ListByType(ctx, client.NewMediaRequest(ctx, &dramav1.ListByTypeRequest{
			DramaType: *params.Type,
			Page:      p,
			PageSize:  ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Year):
		resp, err := s.media.Drama.ListByYear(ctx, client.NewMediaRequest(ctx, &dramav1.ListByYearRequest{
			Year:     *params.Year,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	default:
		resp, err := s.media.Drama.ListAll(ctx, client.NewMediaRequest(ctx, &dramav1.ListAllRequest{
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	}
}

// ===== 内部工具 =====

// orderFieldOf 把对外排序维度映射成下游 OrderField (drama 无 RATING)。
// 比较 enum 字符串值 (而非生成的常量名): 常量名会随每次 oapi-codegen 重生成的
// 全局冲突消解而 flip-flop (裸名 <-> 带前缀), 字符串值由 OpenAPI 契约固定, 稳定。
func orderFieldOf(by api.RankDramaParamsBy) dramav1.OrderField {
	switch by {
	case "view":
		return dramav1.OrderField_ORDER_FIELD_VIEW_COUNT
	case "favorite":
		return dramav1.OrderField_ORDER_FIELD_FAVORITE_COUNT
	case "release":
		return dramav1.OrderField_ORDER_FIELD_RELEASE_DATE
	default:
		return dramav1.OrderField_ORDER_FIELD_UNSPECIFIED
	}
}

// resolvePage 解析分页参数, 应用默认值 (page=1, pageSize=20)。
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

// nonEmpty 判断指针字符串非 nil 且非空。
func nonEmpty(s *string) bool { return s != nil && *s != "" }

// parseTagIDs 解析 "1,2,3" → []int64。非法返回 connect InvalidArgument。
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
