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
	"log/slog"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass-v3/gen/media/anime/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

// Service 编排 anime BFF 对下游 media 的调用。
type Service struct {
	media  *client.MediaClients
	logger *slog.Logger
}

// NewService 构造 anime 编排层。
func NewService(media *client.MediaClients, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{media: media, logger: logger}
}

// GetDetail 取详情 (主体 + 集 + tagIds), 一次拿全。
func (s *Service) GetDetail(ctx context.Context, id int64) (*animev1.AnimeDetail, error) {
	resp, err := s.media.Anime.GetByID(ctx, client.NewMediaRequest(ctx, &animev1.GetByIDRequest{Id: id}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Detail, nil
}

// ListEpisodes 取某动漫所有集 (含可播放 URL)。
func (s *Service) ListEpisodes(ctx context.Context, animeID int64) ([]*animev1.EpisodeView, error) {
	resp, err := s.media.Anime.ListEpisodes(ctx, client.NewMediaRequest(ctx, &animev1.ListEpisodesRequest{AnimeId: animeID}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Episodes, nil
}

// GetEpisode 取某动漫指定集。
func (s *Service) GetEpisode(ctx context.Context, animeID int64, num int32) (*animev1.EpisodeView, error) {
	resp, err := s.media.Anime.GetEpisodeByNum(ctx, client.NewMediaRequest(ctx, &animev1.GetEpisodeByNumRequest{
		AnimeId:    animeID,
		EpisodeNum: num,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Episode, nil
}

// IncrementView 观看数 +1 (用户点开播放时)。
func (s *Service) IncrementView(ctx context.Context, id int64) error {
	_, err := s.media.Anime.IncrementViewCount(ctx, client.NewMediaRequest(ctx, &animev1.IncrementViewCountRequest{Id: id}))
	return err
}

// Search 关键词搜索。
func (s *Service) Search(ctx context.Context, keyword string, page, pageSize *int32) (*animev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Anime.SearchByKeyword(ctx, client.NewMediaRequest(ctx, &animev1.SearchByKeywordRequest{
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
func (s *Service) Rank(ctx context.Context, by api.RankAnimeParamsBy, page, pageSize *int32) (*animev1.Page, error) {
	p, ps := resolvePage(page, pageSize)
	resp, err := s.media.Anime.ListByOrder(ctx, client.NewMediaRequest(ctx, &animev1.ListByOrderRequest{
		OrderBy:  orderFieldOf(by),
		Page:     p,
		PageSize: ps,
	}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// List 是统一列表端点的核心编排: 按 query 参数分发到不同下游 RPC。
//
// 互斥优先级 (高→低): tag(+season) > season > type > studio > year > 全部。
// (优先级定义见 api/openapi/gateway.yaml listAnime 描述)
func (s *Service) List(ctx context.Context, params api.ListAnimeParams) (*animev1.Page, error) {
	p, ps := resolvePage(params.Page, params.PageSize)

	switch {
	case nonEmpty(params.Tag):
		tagIDs, err := parseTagIDs(*params.Tag)
		if err != nil {
			return nil, err
		}
		// tag + season → ListByFilter; 仅 tag → ListByTags
		if nonEmpty(params.Season) {
			resp, err := s.media.Anime.ListByFilter(ctx, client.NewMediaRequest(ctx, &animev1.ListByFilterRequest{
				Season:   *params.Season,
				TagIds:   tagIDs,
				Page:     p,
				PageSize: ps,
			}))
			if err != nil {
				return nil, err
			}
			return resp.Msg.Page, nil
		}
		resp, err := s.media.Anime.ListByTags(ctx, client.NewMediaRequest(ctx, &animev1.ListByTagsRequest{
			TagIds:   tagIDs,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Season):
		resp, err := s.media.Anime.ListBySeason(ctx, client.NewMediaRequest(ctx, &animev1.ListBySeasonRequest{
			Season:   *params.Season,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Type):
		resp, err := s.media.Anime.ListByType(ctx, client.NewMediaRequest(ctx, &animev1.ListByTypeRequest{
			AnimeType: *params.Type,
			Page:      p,
			PageSize:  ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Studio):
		resp, err := s.media.Anime.ListByStudio(ctx, client.NewMediaRequest(ctx, &animev1.ListByStudioRequest{
			Studio:   *params.Studio,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	case nonEmpty(params.Year):
		resp, err := s.media.Anime.ListByYear(ctx, client.NewMediaRequest(ctx, &animev1.ListByYearRequest{
			Year:     *params.Year,
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil

	default:
		resp, err := s.media.Anime.ListAll(ctx, client.NewMediaRequest(ctx, &animev1.ListAllRequest{
			Page:     p,
			PageSize: ps,
		}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Page, nil
	}
}

// Query 是重构后的统一筛选入口: 把可组合 body 1:1 转成下游 anime.Query, 无优先级路由。
func (s *Service) Query(ctx context.Context, in *api.AnimeQueryInput) (*animev1.Page, error) {
	if in == nil {
		in = &api.AnimeQueryInput{}
	}
	p, ps := resolvePage(in.Page, in.PageSize)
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
		req.Keyword = *in.Keyword
	}
	if in.Order != nil {
		req.OrderBy = orderFieldOf(api.RankAnimeParamsBy(*in.Order))
	}
	resp, err := s.media.Anime.Query(ctx, client.NewMediaRequest(ctx, req))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Page, nil
}

// ListUsedTypes / Studios / Seasons / Years: 取主表筛选维度在用值 (去重), 喂前端下拉。
func (s *Service) ListUsedTypes(ctx context.Context) ([]string, error) {
	resp, err := s.media.Anime.ListUsedTypes(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedTypesRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Types, nil
}

func (s *Service) ListUsedStudios(ctx context.Context) ([]string, error) {
	resp, err := s.media.Anime.ListUsedStudios(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedStudiosRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Studios, nil
}

func (s *Service) ListUsedSeasons(ctx context.Context) ([]string, error) {
	resp, err := s.media.Anime.ListUsedSeasons(ctx, client.NewMediaRequest(ctx, &animev1.ListUsedSeasonsRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Seasons, nil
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
//   ① anime.ListUsedTagIDs → 在用 tag_id (去重)
//   ② tag.ListByIDs(ids)   → 换成 {id, name, tagType}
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
func orderFieldOf(by api.RankAnimeParamsBy) animev1.OrderField {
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
