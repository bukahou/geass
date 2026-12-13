package threed

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
)

// Episode 是一集的播放信息 (后端用 URLBuilder 拼好的成品 URL)。
type Episode struct {
	Num int32
	URL string
}

// ThreedDetail 详情视图: 主体 + 分集 URL 列表 + tag IDs。
// Episodes: N 条多集嵌套 URL (process-threed.sh 永远嵌 <NN>/, 跟 anime 同模式, 不论几集)。
//
//	total_episodes=1 → 1 条 (<folder>/01/index.m3u8)
//	total_episodes>1 → N 条 (<folder>/<NN>/index.m3u8)
type ThreedDetail struct {
	*Threed
	Episodes []Episode
	TagIDs   []int64
	// StillURLs 剧照完整 URL, 顺序 = jp-1..N; 无剧照为空切片。
	StillURLs []string
}

type Page struct {
	Items    []*Threed
	Total    int64
	Page     int
	PageSize int
}

// Service 是 threed 资源的业务层接口。
type Service interface {
	GetByID(ctx context.Context, id int64) (*ThreedDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Threed, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)
	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	// tagIDs 非空时再按标签 AND 筛。
	ListByStudio(ctx context.Context, studio string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListBySeries(ctx context.Context, series string, tagIDs []int64, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数 (count 倒序) + 配图 (最新发布那部的第一张剧照, 没有取封面)。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)
	// ListFacetStats / GetFacetSummary: 维度统计 (见 av 同名方法)。
	ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error)
	// ListByFilter 组合筛选; 条件在本类做不到 (矛盾 / 没有的维度或排序) 返回 shared.ErrFilterInvalid / ErrDimUnsupported。
	ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error)
	// GetFilterCounts 组合筛选各选项的作品数 (按全部作品算)。
	GetFilterCounts(ctx context.Context) (shared.FilterCounts, error)
	GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error)
	// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)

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

func (s *service) GetByID(ctx context.Context, id int64) (*ThreedDetail, error) {
	t, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}
	s.enrichCoverURL(t)

	tagIDs, err := s.repo.ListTagIDsByThreedID(ctx, id)
	if err != nil {
		return nil, err
	}

	return &ThreedDetail{
		Threed:    t,
		Episodes:  s.buildEpisodes(t),
		TagIDs:    tagIDs,
		StillURLs: s.urlBuilder.BuildStillURLs(t.MediaFolder, stillPattern, t.StillsCount),
	}, nil
}

// stillPattern 剧照文件名约定, 与 av / 里番相同: <MediaFolder>stills/jp-{1..N}.jpg。
const stillPattern = "stills/jp-%d.jpg"

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Threed, error) {
	items, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, t := range items {
		s.enrichCoverURL(t)
	}
	return items, nil
}

// ============ 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	})
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, offset, limit)
	})
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	})
}

// ============ 维度筛选 ============

func (s *service) ListByStudio(ctx context.Context, studio string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.ListByStudio(ctx, studio, tagIDs, offset, limit)
	})
}

func (s *service) ListBySeries(ctx context.Context, series string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.ListBySeries(ctx, series, tagIDs, offset, limit)
	})
}

// ============ Tag 筛选 ============

func (s *service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error) {
	if len(tagIDs) == 0 {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.ListByTagIDs(ctx, tagIDs, offset, limit)
	})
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

type listFn func(ctx context.Context, offset, limit int) ([]*Threed, int64, error)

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
	for _, t := range items {
		s.enrichCoverURL(t)
	}
	return &Page{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *service) enrichCoverURL(t *Threed) {
	if t == nil {
		return
	}
	t.CoverURL = s.urlBuilder.BuildCoverURL(t.CoverURL)
	t.BackdropURL = s.urlBuilder.BuildFirstStillURL(t.MediaFolder, stillPattern, t.StillsCount)
}

// imagesOf 一批作品的配图: 第一张剧照, 没有剧照取封面 (标签配图用)。
func (s *service) imagesOf(ctx context.Context, ids []int64) (map[int64]string, error) {
	items, err := s.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(items))
	for _, t := range items {
		out[t.ID] = shared.FirstNonEmpty(t.BackdropURL, t.CoverURL)
	}
	return out, nil
}

// buildEpisodes 多集嵌套拼分集 URL (后端拼, 前端纯消费)。
//
// threed 转码脚本 process-threed.sh 永远把每集嵌入 <NN>/ 子目录 (跟 anime 同模式),
// 不论 total_episodes 是 1 还是多少, S3 路径都是 <folder>/<NN>/index.m3u8。
// 所以这里**永远走 BuildMultiEpisodeURL**, 不再按集数切换 Single/Multi
// (BuildSingleEpisodeURL 是给 lifan/av 那种 <folder>/index.m3u8 扁平结构用的)。
//
//   - total_episodes <=0 (DB NULL=未知): 当 1 集处理, 输出 1 条 <folder>/01/index.m3u8
//   - total_episodes >=1: N 条 <folder>/<NN>/index.m3u8
func (s *service) buildEpisodes(t *Threed) []Episode {
	if t == nil {
		return nil
	}
	episodeCount := t.TotalEpisodes
	if episodeCount <= 0 {
		episodeCount = 1
	}
	eps := make([]Episode, 0, episodeCount)
	for i := int32(1); i <= episodeCount; i++ {
		eps = append(eps, Episode{
			Num: i,
			URL: s.urlBuilder.BuildMultiEpisodeURL(t.MediaFolder, t.MediaFormat, i),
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

// ListReleaseYearCounts 透传 repo。
func (s *service) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return s.repo.ListReleaseYearCounts(ctx)
}

// ============ 组合筛选 ============

// ListByFilter 见接口注释: 先判条件, 再走统一分页。
func (s *service) ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error) {
	if err := filterSource.Validate(dimColumns, f); err != nil {
		return nil, err
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Threed, int64, error) {
		return s.repo.ListByFilter(ctx, f, offset, limit)
	})
}

// GetFilterCounts 透传 repo。
func (s *service) GetFilterCounts(ctx context.Context) (shared.FilterCounts, error) {
	return s.repo.CountFilterOptions(ctx)
}
