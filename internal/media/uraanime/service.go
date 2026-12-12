package uraanime

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
)

// UraAnimeDetail 是详情视图: 主体 + 单集 URL + tag IDs。
// 跟 av.AVDetail 同结构 (单集型, URL 是单字段)。
type UraAnimeDetail struct {
	*UraAnime
	URL       string
	TagIDs    []int64
	StillURLs []string
}

type Page struct {
	Items    []*UraAnime
	Total    int64
	Page     int
	PageSize int
}

// Service 是 ura_anime 资源的业务层接口 (13 个方法)。
type Service interface {
	GetByID(ctx context.Context, id int64) (*UraAnimeDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*UraAnime, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	// ListBySeries / ListByMaker: tagIDs 非空时再按标签 AND 筛。ListBySeries 按卷号正序。
	ListBySeries(ctx context.Context, series string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListByMaker(ctx context.Context, maker string, tagIDs []int64, page, pageSize int) (*Page, error)
	// ListByLabel 品牌 (按字节精确匹配), tagIDs 非空时再按标签 AND 筛。
	ListByLabel(ctx context.Context, label string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error)

	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	// Query 全维度可组合筛选 (重构统一入口)。
	Query(ctx context.Context, f QueryFilter, page, pageSize int) (*Page, error)

	GetURL(ctx context.Context, id int64) (string, error)

	// ListUsedTagIDs 取 uraanime 在用题材标签 (去重 tag_id)。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数 (count 倒序) + 配图 (最新发布那部的第一张剧照, 没有取封面)。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)
	// ListFacetStats / GetFacetSummary / ListReleaseYearCounts: 维度统计 (见 av 同名方法)。
	ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int) ([]shared.FacetStat, error)
	// ListByFilter 组合筛选; 条件在本类做不到 (矛盾 / 没有的维度或排序) 返回 shared.ErrFilterInvalid / ErrDimUnsupported。
	ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error)
	// GetFilterCounts 组合筛选各选项的作品数 (按全部作品算)。
	GetFilterCounts(ctx context.Context) (shared.FilterCounts, error)
	GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error)
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)
	// ListUsedX 取主表筛选维度在用值 (去重), 喂前端筛选下拉。
	ListUsedSeries(ctx context.Context) ([]string, error)
	ListUsedMakers(ctx context.Context) ([]string, error)
	ListUsedYears(ctx context.Context) ([]string, error)

	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type service struct {
	repo       Repository
	urlBuilder *shared.URLBuilder
}

func NewService(repo Repository, urlBuilder *shared.URLBuilder) Service {
	return &service{
		repo:       repo,
		urlBuilder: urlBuilder,
	}
}

// ============ 单条 / 批量 ============

func (s *service) GetByID(ctx context.Context, id int64) (*UraAnimeDetail, error) {
	u, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	s.enrichCoverURL(u)

	tagIDs, err := s.repo.ListTagIDsByUraAnimeID(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := &UraAnimeDetail{
		UraAnime:  u,
		URL:       s.buildURL(u),
		TagIDs:    tagIDs,
		StillURLs: s.urlBuilder.BuildStillURLs(u.MediaFolder, stillPattern, u.StillsCount),
	}
	return detail, nil
}

// stillPattern 剧照文件名约定, 与 av 相同: <MediaFolder>stills/jp-{1..N}.jpg。
// ⚠️ 由 lifan-info skill 与 scripts/fetch_lifan_info.py 按此命名落盘;
// 改这里必须同时改那两处, 否则 URL 全部 404。
const stillPattern = "stills/jp-%d.jpg"

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*UraAnime, error) {
	items, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, u := range items {
		s.enrichCoverURL(u)
	}
	return items, nil
}

// ============ 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListBySeries(ctx context.Context, series string, tagIDs []int64, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListBySeries(ctx, series, tagIDs, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByLabel(ctx context.Context, label string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListByLabel(ctx, label, tagIDs, offset, limit)
	})
}

func (s *service) ListByMaker(ctx context.Context, maker string, tagIDs []int64, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListByMaker(ctx, maker, tagIDs, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListByYear(ctx, year, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ============ Tag 筛选 ============

func (s *service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error) {
	if len(tagIDs) == 0 {
		return s.ListAll(ctx, page, pageSize)
	}

	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListByTagIDs(ctx, tagIDs, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Query 全维度可组合筛选: 透传 filter 给 repo 动态拼 WHERE, 走统一分页。
func (s *service) Query(ctx context.Context, f QueryFilter, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.Query(ctx, f, offset, limit)
	}
	return s.paginate(ctx, page, pageSize, fetchFn)
}

// ============ URL / Tag ID ============

func (s *service) GetURL(ctx context.Context, id int64) (string, error) {
	u, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", nil
	}

	url := s.buildURL(u)
	return url, nil
}

// ListUsedTagIDs 取 uraanime 在用题材标签 (去重)。透传 repo。
func (s *service) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListUsedTagIDs(ctx)
}

// ListUsedX 透传 repo, 取主表筛选维度在用值。
func (s *service) ListUsedSeries(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedSeries(ctx)
}

func (s *service) ListUsedMakers(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedMakers(ctx)
}

func (s *service) ListUsedYears(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedYears(ctx)
}

// ============ 统计变更 (直接透传 repo) ============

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

type listFn func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error)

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

	for _, u := range items {
		s.enrichCoverURL(u)
	}

	result := &Page{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	return result, nil
}

// enrichCoverURL 拼封面与横版图 (第一张剧照) 的完整 URL。
func (s *service) enrichCoverURL(u *UraAnime) {
	if u == nil {
		return
	}
	u.CoverURL = s.urlBuilder.BuildCoverURL(u.CoverURL)
	u.BackdropURL = s.urlBuilder.BuildFirstStillURL(u.MediaFolder, stillPattern, u.StillsCount)
}

// imagesOf 一批作品的配图: 第一张剧照, 没有剧照取封面 (标签配图用)。
func (s *service) imagesOf(ctx context.Context, ids []int64) (map[int64]string, error) {
	items, err := s.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(items))
	for _, u := range items {
		out[u.ID] = shared.FirstNonEmpty(u.BackdropURL, u.CoverURL)
	}
	return out, nil
}

// buildURL: 单集型, 用 BuildSingleEpisodeURL。
func (s *service) buildURL(u *UraAnime) string {
	if u == nil {
		return ""
	}
	return s.urlBuilder.BuildSingleEpisodeURL(u.MediaFolder, u.MediaFormat)
}

// ListUsedTagCounts 在用标签 + 作品数 + 配图 (见 shared.TagCountsWithImages)。
func (s *service) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	return shared.TagCountsWithImages(ctx, s.repo, limit, s.imagesOf)
}

// ListFacetStats 见接口注释。
func (s *service) ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int) ([]shared.FacetStat, error) {
	return shared.FacetStats(ctx, s.repo, dimColumns, dim, keyword, limit, s.urlBuilder)
}

// GetFacetSummary 见接口注释。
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
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*UraAnime, int64, error) {
		return s.repo.ListByFilter(ctx, f, offset, limit)
	})
}

// GetFilterCounts 透传 repo。
func (s *service) GetFilterCounts(ctx context.Context) (shared.FilterCounts, error) {
	return s.repo.CountFilterOptions(ctx)
}
