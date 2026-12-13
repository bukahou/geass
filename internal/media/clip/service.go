package clip

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
)

// Episode 是一集的播放信息 (后端用 URLBuilder 拼好的成品 URL)。
type Episode struct {
	Num int32
	URL string
}

// ClipDetail 详情视图: 主体 + 分集 URL 列表 + tag IDs。
// Episodes: N 条多集嵌套 URL (process-clip.sh 永远嵌 <NN>/, 跟 anime/threed 同模式, 不论几集)。
//
//	total_episodes<=0/1 → 1 条 (<folder>/01/index.m3u8)
//	total_episodes>1   → N 条 (<folder>/<NN>/index.m3u8)
type ClipDetail struct {
	*Clip
	Episodes []Episode
	TagIDs   []int64
}

type Page struct {
	Items    []*Clip
	Total    int64
	Page     int
	PageSize int
}

// Service 是 clip 资源的业务层接口。
type Service interface {
	GetByID(ctx context.Context, id int64) (*ClipDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Clip, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)
	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	// ListByActor: tagIDs 非空时再按标签 AND 筛。
	ListByActor(ctx context.Context, actor string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListUsedActors(ctx context.Context) ([]string, error)

	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数 (count 倒序) + 配图 (最新入库那部的封面; 短剧没有剧照, 发行日也不可靠)。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)
	// ListFacetStats / GetFacetSummary: 维度统计 (见 av 同名方法)。
	ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error)
	// ListByFilter 组合筛选; 条件在本类做不到 (矛盾 / 没有的维度或排序) 返回 shared.ErrFilterInvalid / ErrDimUnsupported。
	ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error)
	// GetFilterCounts 组合筛选各选项的作品数 (按全部作品算)。
	GetFilterCounts(ctx context.Context) (shared.FilterCounts, error)
	GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error)

	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type service struct {
	repo       Repository
	urlBuilder *shared.URLBuilder
}

func NewService(repo Repository, urlBuilder *shared.URLBuilder) Service {
	return &service{repo: repo, urlBuilder: urlBuilder}
}

// ============ 单条 / 批量 ============

func (s *service) GetByID(ctx context.Context, id int64) (*ClipDetail, error) {
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, nil
	}
	s.enrichCoverURL(c)

	tagIDs, err := s.repo.ListTagIDsByClipID(ctx, id)
	if err != nil {
		return nil, err
	}

	return &ClipDetail{
		Clip:     c,
		Episodes: s.buildEpisodes(c),
		TagIDs:   tagIDs,
	}, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Clip, error) {
	items, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range items {
		s.enrichCoverURL(c)
	}
	return items, nil
}

// ============ 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	})
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, offset, limit)
	})
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	})
}

// ============ Tag 筛选 ============

func (s *service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error) {
	if len(tagIDs) == 0 {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
		return s.repo.ListByTagIDs(ctx, tagIDs, offset, limit)
	})
}

// ============ 演员筛选 (clip 独有) ============

func (s *service) ListByActor(ctx context.Context, actor string, tagIDs []int64, page, pageSize int) (*Page, error) {
	if actor == "" {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
		return s.repo.ListByActor(ctx, actor, tagIDs, offset, limit)
	})
}

func (s *service) ListUsedActors(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedActors(ctx)
}

// ============ Tag ID ============

func (s *service) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListUsedTagIDs(ctx)
}

// ============ 统计变更 (透传) ============

func (s *service) IncrementViewCount(ctx context.Context, id int64) error {
	return s.repo.IncrementViewCount(ctx, id)
}

func (s *service) IncrementFavoriteCount(ctx context.Context, id int64) error {
	return s.repo.IncrementFavoriteCount(ctx, id)
}

func (s *service) DecrementFavoriteCount(ctx context.Context, id int64) error {
	return s.repo.DecrementFavoriteCount(ctx, id)
}

// ============ 内部辅助 ============

type listFn func(ctx context.Context, offset, limit int) ([]*Clip, int64, error)

func (s *service) paginate(ctx context.Context, page, pageSize int, fn listFn) (*Page, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	items, total, err := fn(ctx, offset, pageSize)
	if err != nil {
		return nil, err
	}
	for _, c := range items {
		s.enrichCoverURL(c)
	}
	return &Page{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *service) enrichCoverURL(c *Clip) {
	if c == nil {
		return
	}
	c.CoverURL = s.urlBuilder.BuildCoverURL(c.CoverURL)
}

// imagesOf 一批作品的配图: 封面 (短剧没有剧照; 标签配图用)。
func (s *service) imagesOf(ctx context.Context, ids []int64) (map[int64]string, error) {
	items, err := s.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(items))
	for _, c := range items {
		out[c.ID] = c.CoverURL
	}
	return out, nil
}

// buildEpisodes 多集嵌套拼分集 URL (后端拼, 前端纯消费)。
//
// clip 转码脚本 process-clip.sh 永远把每集嵌入 <NN>/ 子目录 (跟 anime/threed 同模式),
// 不论 total_episodes 是 1 还是多少, S3 路径都是 <folder>/<NN>/index.m3u8。
// 所以这里**永远走 BuildMultiEpisodeURL**, 不按集数切换 Single/Multi。
//
//   - total_episodes <=0 (DB NULL=未知): 当 1 集处理, 输出 1 条 <folder>/01/index.m3u8
//   - total_episodes >=1: N 条 <folder>/<NN>/index.m3u8
func (s *service) buildEpisodes(c *Clip) []Episode {
	if c == nil {
		return nil
	}
	episodeCount := c.TotalEpisodes
	if episodeCount <= 0 {
		episodeCount = 1
	}
	eps := make([]Episode, 0, episodeCount)
	for i := int32(1); i <= episodeCount; i++ {
		eps = append(eps, Episode{
			Num: i,
			URL: s.urlBuilder.BuildMultiEpisodeURL(c.MediaFolder, c.MediaFormat, i),
		})
	}
	return eps
}

// ListUsedTagCounts 在用标签 + 作品数 + 配图 (见 shared.TagCountsWithImages)。
func (s *service) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	return shared.TagCountsWithImages(ctx, s.repo, limit, s.imagesOf)
}

// ListFacetStats 维度取值 + 作品数 + 配图。
func (s *service) ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error) {
	return shared.FacetStats(ctx, s.repo, dimColumns, dim, keyword, limit, order, s.urlBuilder)
}

// GetFacetSummary 维度取值的说明。
func (s *service) GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error) {
	return shared.FacetSummaryOf(ctx, s.repo, dimColumns, q, summarySource.CastSep)
}

// ============ 组合筛选 ============

// ListByFilter 见接口注释: 先判条件, 再走统一分页。
func (s *service) ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error) {
	if err := filterSource.Validate(dimColumns, f); err != nil {
		return nil, err
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Clip, int64, error) {
		return s.repo.ListByFilter(ctx, f, offset, limit)
	})
}

// GetFilterCounts 透传 repo。
func (s *service) GetFilterCounts(ctx context.Context) (shared.FilterCounts, error) {
	return s.repo.CountFilterOptions(ctx)
}
