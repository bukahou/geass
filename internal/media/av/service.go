package av

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
)

// AVDetail 是详情视图: 主体 + 单集 URL + tag IDs。
// 跟 anime/drama 的差异: URL 是**单字段**, 不是数组 (因为单集型只有 1 个视频)。
type AVDetail struct {
	*AV
	URL    string
	TagIDs []int64
	// StillURLs 是剧照完整 URL, 顺序 = jp-1..N; 无剧照为空切片 (非 nil, 契约层稳定输出 [])。
	StillURLs []string
}

type Page struct {
	Items    []*AV
	Total    int64
	Page     int
	PageSize int
}

// Service 是 av 资源的业务层接口 (15 个方法)。
type Service interface {
	GetByID(ctx context.Context, id int64) (*AVDetail, error)
	GetByCode(ctx context.Context, code string) (*AVDetail, error) // av 独有
	ListByIDs(ctx context.Context, ids []int64) ([]*AV, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	// ListByActress / ListByMaker / ListBySeries: tagIDs 非空时再按标签 AND 筛。
	ListByActress(ctx context.Context, actress string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListByMaker(ctx context.Context, maker string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListBySeries(ctx context.Context, series string, tagIDs []int64, page, pageSize int) (*Page, error)
	// ListByLabel 品牌 (按字节精确匹配), tagIDs 非空时再按标签 AND 筛。
	ListByLabel(ctx context.Context, label string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error)

	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	// Query 全维度可组合筛选 (重构统一入口)。
	Query(ctx context.Context, f QueryFilter, page, pageSize int) (*Page, error)

	GetURL(ctx context.Context, id int64) (string, error)

	// ListUsedTagIDs 取 av 在用题材标签 (去重 tag_id)。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数 (count 倒序) + 配图 (最新发布那部的第一张剧照, 没有取封面)。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)
	// ListFacetStats 维度取值 + 作品数 + 配图 (见 shared.AggregateFacetStats)。
	ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error)
	// ListByFilter 组合筛选; 条件在本类做不到 (矛盾 / 没有的维度或排序) 返回 shared.ErrFilterInvalid / ErrDimUnsupported。
	ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error)
	// GetFilterCounts 组合筛选各选项的作品数 (按全部作品算)。
	GetFilterCounts(ctx context.Context) (shared.FilterCounts, error)
	// GetFacetSummary 维度取值的说明。
	GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error)
	// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)
	// ListActresses 取 av 演员列表 (去重)。
	ListActresses(ctx context.Context) ([]string, error)
	// ListActressCounts 主演 + 作品数: 合演按逗号拆开后各记 1 部, 作品数倒序、同数按名字升序。
	ListActressCounts(ctx context.Context, limit int) ([]ActressCount, error)
	// ListUsedX 取主表筛选维度在用值 (去重), 喂前端筛选下拉。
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

func (s *service) GetByID(ctx context.Context, id int64) (*AVDetail, error) {
	a, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}

	detail, err := s.toDetail(ctx, a)
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetByCode 是 av 高频入口 (按番号查询, UNIQUE 索引精确匹配)。
func (s *service) GetByCode(ctx context.Context, code string) (*AVDetail, error) {
	a, err := s.repo.GetByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}

	detail, err := s.toDetail(ctx, a)
	if err != nil {
		return nil, err
	}
	return detail, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*AV, error) {
	items, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, a := range items {
		s.enrichCoverURL(a)
	}
	return items, nil
}

// ============ 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByActress(ctx context.Context, actress string, tagIDs []int64, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByActress(ctx, actress, tagIDs, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListBySeries(ctx context.Context, series string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListBySeries(ctx, series, tagIDs, offset, limit)
	})
}

func (s *service) ListByLabel(ctx context.Context, label string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByLabel(ctx, label, tagIDs, offset, limit)
	})
}

func (s *service) ListByMaker(ctx context.Context, maker string, tagIDs []int64, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByMaker(ctx, maker, tagIDs, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByYear(ctx, year, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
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

	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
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
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.Query(ctx, f, offset, limit)
	}
	return s.paginate(ctx, page, pageSize, fetchFn)
}

// ============ URL / Tag ID ============

func (s *service) GetURL(ctx context.Context, id int64) (string, error) {
	a, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	if a == nil {
		return "", nil
	}

	url := s.buildURL(a)
	return url, nil
}

// ListUsedTagIDs 取 av 在用题材标签 (去重)。透传 repo。
func (s *service) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListUsedTagIDs(ctx)
}

// ListActresses 取 av 演员列表 (去重)。透传 repo。
func (s *service) ListActresses(ctx context.Context) ([]string, error) {
	return s.repo.ListActresses(ctx)
}

// ActressCount 是一位主演及其作品数。
type ActressCount struct {
	Name     string
	Count    int
	ImageURL string // 她最新发布那部的封面完整 URL; 没有为空串
}

// ListActressCounts 主演 + 作品数 + 配图。
//
// ⭐ 拆分合演是本模块的领域规则: 原串 "鷲尾めい, 凪ひかる" (逗号后带空格, 实测写法)
// 拆成两位, 各记一部。⛔ 不交给网关 / 前端 —— 各拆一遍必然漂移。
// 计数、排序 (count DESC, name ASC)、配图与维度统计的 DimActress 是同一份实现 (shared.AggregateFacetStats)。
func (s *service) ListActressCounts(ctx context.Context, limit int) ([]ActressCount, error) {
	stats, err := s.ListFacetStats(ctx, shared.DimActress, "", limit, shared.FacetOrderCount)
	if err != nil {
		return nil, err
	}
	out := make([]ActressCount, 0, len(stats))
	for _, st := range stats {
		out = append(out, ActressCount{Name: st.Value, Count: st.Count, ImageURL: st.Image})
	}
	return out, nil
}

// ListFacetStats 见接口注释。
func (s *service) ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, order shared.FacetOrder) ([]shared.FacetStat, error) {
	return shared.FacetStats(ctx, s.repo, dimColumns, dim, keyword, limit, order, s.urlBuilder)
}

// GetFacetSummary 见接口注释。
func (s *service) GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error) {
	return shared.FacetSummaryOf(ctx, s.repo, dimColumns, q, summarySource.CastSep)
}

// ListReleaseYearCounts 透传 repo。
func (s *service) ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error) {
	return s.repo.ListReleaseYearCounts(ctx)
}

// ListUsedX 透传 repo, 取主表筛选维度在用值。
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

type listFn func(ctx context.Context, offset, limit int) ([]*AV, int64, error)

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

	for _, a := range items {
		s.enrichCoverURL(a)
	}

	result := &Page{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	return result, nil
}

// toDetail 组装 AVDetail (cover URL enrich + 单集 URL 拼接 + tag IDs)。
func (s *service) toDetail(ctx context.Context, a *AV) (*AVDetail, error) {
	s.enrichCoverURL(a)

	tagIDs, err := s.repo.ListTagIDsByAVID(ctx, a.ID)
	if err != nil {
		return nil, err
	}

	detail := &AVDetail{
		AV:        a,
		URL:       s.buildURL(a),
		TagIDs:    tagIDs,
		StillURLs: s.urlBuilder.BuildStillURLs(a.MediaFolder, stillPattern, a.StillsCount),
	}
	return detail, nil
}

// stillPattern 是 av 剧照的文件名模板 (转码脚本按此命名写入 S3)。
// 这条约定只在这里 (读) 与转码脚本 (写) 两处出现; 前端只消费成品 URL
// (媒体 URL 一律后端拼接)。drama 用的是不带 jp- 前缀的模板。
const stillPattern = "stills/jp-%d.jpg"

// enrichCoverURL 拼封面与横版图 (第一张剧照) 的完整 URL。
func (s *service) enrichCoverURL(a *AV) {
	if a == nil {
		return
	}
	a.CoverURL = s.urlBuilder.BuildCoverURL(a.CoverURL)
	a.BackdropURL = s.urlBuilder.BuildFirstStillURL(a.MediaFolder, stillPattern, a.StillsCount)
}

// imagesOf 一批作品的配图: 第一张剧照, 没有剧照取封面 (标签配图用)。
func (s *service) imagesOf(ctx context.Context, ids []int64) (map[int64]string, error) {
	items, err := s.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(items))
	for _, a := range items {
		out[a.ID] = shared.FirstNonEmpty(a.BackdropURL, a.CoverURL)
	}
	return out, nil
}

// buildURL: av 是单集型, 用 BuildSingleEpisodeURL (无 episode_num)。
func (s *service) buildURL(a *AV) string {
	if a == nil {
		return ""
	}
	return s.urlBuilder.BuildSingleEpisodeURL(a.MediaFolder, a.MediaFormat)
}

// ListUsedTagCounts 在用标签 + 作品数 + 配图 (见 shared.TagCountsWithImages)。
func (s *service) ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error) {
	return shared.TagCountsWithImages(ctx, s.repo, limit, s.imagesOf)
}

// ============ 组合筛选 ============

// ListByFilter 见接口注释: 先判条件, 再走统一分页。
func (s *service) ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error) {
	if err := filterSource.Validate(dimColumns, f); err != nil {
		return nil, err
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByFilter(ctx, f, offset, limit)
	})
}

// GetFilterCounts 透传 repo。
func (s *service) GetFilterCounts(ctx context.Context) (shared.FilterCounts, error) {
	return s.repo.CountFilterOptions(ctx)
}
