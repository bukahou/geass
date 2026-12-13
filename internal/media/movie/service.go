package movie

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
)

// Episode 是一集的播放信息 (后端用 URLBuilder 拼好的成品 URL)。
type Episode struct {
	Num int32
	URL string
}

// MovieDetail 详情视图: 主体 + 播放 URL + tag IDs。
//
// Episodes 恒 1 条 —— 电影单集, 但仍以列表形状返回, 让前端对所有媒体资源
// 保持同一套消费方式 (前端永远拿一个 url 列表, 不判断单多集)。
type MovieDetail struct {
	*Movie
	Episodes []Episode
	TagIDs   []int64
}

type Page struct {
	Items    []*Movie
	Total    int64
	Page     int
	PageSize int
}

// Service 是 movie 资源的业务层接口。
type Service interface {
	GetByID(ctx context.Context, id int64) (*MovieDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Movie, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)
	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	ListByDirector(ctx context.Context, director string, page, pageSize int) (*Page, error)
	ListUsedDirectors(ctx context.Context) ([]string, error)
	ListByActor(ctx context.Context, actor string, page, pageSize int) (*Page, error)
	ListUsedActors(ctx context.Context) ([]string, error)
	ListByCountry(ctx context.Context, country string, page, pageSize int) (*Page, error)
	ListUsedCountries(ctx context.Context) ([]string, error)
	ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error)
	ListUsedYears(ctx context.Context) ([]string, error)

	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数 (count 倒序) + 配图完整 URL。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)

	// ListReleaseYearCounts 各上映年份的作品数 (年份升序)。无业务处理, 透传 repo。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)

	// ListFacetStats 维度取值 + 作品数 + 配图完整 URL (见 shared.AggregateFacetStats); limit <= 0 = 全部。
	ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error)
	// ListByFilter 组合筛选; 条件在本类做不到 (矛盾 / 没有的维度或排序) 返回 shared.ErrFilterInvalid / ErrDimUnsupported。
	ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error)
	// GetFilterCounts 组合筛选各选项的作品数 (按全部作品算)。
	GetFilterCounts(ctx context.Context) (shared.FilterCounts, error)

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

func (s *service) GetByID(ctx context.Context, id int64) (*MovieDetail, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, nil
	}
	s.enrichImageURLs(m)

	tagIDs, err := s.repo.ListTagIDsByMovieID(ctx, id)
	if err != nil {
		return nil, err
	}

	return &MovieDetail{
		Movie:    m,
		Episodes: s.buildEpisodes(m),
		TagIDs:   tagIDs,
	}, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Movie, error) {
	items, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range items {
		s.enrichImageURLs(m)
	}
	return items, nil
}

// ============ 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	})
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, offset, limit)
	})
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	})
}

// ============ 标签筛选 ============

func (s *service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error) {
	if len(tagIDs) == 0 {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListByTagIDs(ctx, tagIDs, offset, limit)
	})
}

// ============ 主创 / 地区 / 年份筛选 ============
//
// 四个 ListByX 同构: 空值一律退化为"全部" —— 前端清空筛选时不必换端点。

func (s *service) ListByDirector(ctx context.Context, director string, page, pageSize int) (*Page, error) {
	if director == "" {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListByDirector(ctx, director, offset, limit)
	})
}

func (s *service) ListByActor(ctx context.Context, actor string, page, pageSize int) (*Page, error) {
	if actor == "" {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListByActor(ctx, actor, offset, limit)
	})
}

func (s *service) ListByCountry(ctx context.Context, country string, page, pageSize int) (*Page, error) {
	if country == "" {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListByCountry(ctx, country, offset, limit)
	})
}

func (s *service) ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error) {
	if year == "" {
		return s.ListAll(ctx, page, pageSize)
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListByYear(ctx, year, offset, limit)
	})
}

func (s *service) ListUsedDirectors(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedDirectors(ctx)
}

func (s *service) ListUsedActors(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedActors(ctx)
}

func (s *service) ListUsedCountries(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedCountries(ctx)
}

func (s *service) ListUsedYears(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedYears(ctx)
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

type listFn func(ctx context.Context, offset, limit int) ([]*Movie, int64, error)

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
	for _, m := range items {
		s.enrichImageURLs(m)
	}
	return &Page{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

// enrichImageURLs 把 DB 里的相对路径拼成 CDN 成品 URL。
// 电影有两张图: 竖版海报 (列表卡) + 横版剧照 (详情页大图)。
func (s *service) enrichImageURLs(m *Movie) {
	if m == nil {
		return
	}
	m.CoverURL = s.urlBuilder.BuildCoverURL(m.CoverURL)
	if m.BackdropURL != "" {
		m.BackdropURL = s.urlBuilder.BuildCoverURL(m.BackdropURL)
	}
}

// buildEpisodes 拼播放 URL (后端拼, 前端纯消费)。
//
// 电影恒单集且转码产出扁平结构 (<folder>/index.m3u8), 所以【永远走
// BuildSingleEpisodeURL】, 不像 threed/clip 那样嵌 <NN>/ 子目录。
// 仍包成 1 条列表: 前端对所有媒体资源用同一套渲染路径。
func (s *service) buildEpisodes(m *Movie) []Episode {
	if m == nil {
		return nil
	}
	return []Episode{{
		Num: 1,
		URL: s.urlBuilder.BuildSingleEpisodeURL(m.MediaFolder, m.MediaFormat),
	}}
}

// ListUsedTagCounts 在用标签 + 作品数; 配图路径拼成完整 URL (与封面同一个 URLBuilder)。
func (s *service) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	rows, err := s.repo.ListUsedTagCounts(ctx, limit)
	if err != nil {
		return nil, err
	}
	return shared.TagImagesToURLs(rows, s.urlBuilder), nil
}

func (s *service) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return s.repo.ListReleaseYearCounts(ctx)
}

// ListFacetStats 见接口注释。
func (s *service) ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error) {
	return shared.FacetStats(ctx, s.repo, dimColumns, dim, keyword, limit, order, s.urlBuilder)
}

// ============ 组合筛选 ============

// ListByFilter 见接口注释: 先判条件, 再走统一分页。
func (s *service) ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error) {
	if err := filterSource.Validate(dimColumns, f); err != nil {
		return nil, err
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Movie, int64, error) {
		return s.repo.ListByFilter(ctx, f, offset, limit)
	})
}

// GetFilterCounts 透传 repo。
func (s *service) GetFilterCounts(ctx context.Context) (shared.FilterCounts, error) {
	return s.repo.CountFilterOptions(ctx)
}
