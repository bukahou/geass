package drama

import (
	"context"

	"github.com/bukahou/geass-v3/internal/media/shared"
)

// EpisodeURL 是单集播放 URL 的视图 (无 Episode struct, 因为 drama 无 drama_episodes 子表)。
// 跟 anime.EpisodeView 比, 没有集标题 (drama 不存每集详情)。
type EpisodeURL struct {
	EpisodeNum int32
	URL        string
}

// DramaDetail 是详情视图: 主体 + 所有集 URL + tag ID 列表。
// 跟 anime.AnimeDetail 比, episodes 字段是 EpisodeURL[] (不是 EpisodeView[])。
type DramaDetail struct {
	*Drama
	Episodes []*EpisodeURL
	TagIDs   []int64
}

// Page 是分页列表的统一返回结构。
type Page struct {
	Items    []*Drama
	Total    int64
	Page     int
	PageSize int
}

// Service 是 drama 资源的业务层接口 (16 个方法, 跟 anime.Service 1:1 对照少 2 多 1)。
//
// 关键差异 (跟 anime.Service):
//   - 删 GetEpisodes / GetEpisodeByNum (drama 无 episode 子表)
//   - 加 ListEpisodeURLs / GetEpisodeURL (按 total_episodes 动态生成)
//   - 删 ListByStudio / ListBySeason / ListByFilter (season+tags)
//   - 加 ListByCountry / ListByCountryAndTags / ListByFilter (country+tags)
type Service interface {
	GetByID(ctx context.Context, id int64) (*DramaDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Drama, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	ListByType(ctx context.Context, dramaType string, page, pageSize int) (*Page, error)
	ListByCountry(ctx context.Context, country string, page, pageSize int) (*Page, error)
	ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error)

	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)
	ListByFilter(ctx context.Context, country string, tagIDs []int64, page, pageSize int) (*Page, error)
	// Query 全维度可组合筛选 (重构统一入口)。
	Query(ctx context.Context, f QueryFilter, page, pageSize int) (*Page, error)

	ListEpisodeURLs(ctx context.Context, dramaID int64) ([]*EpisodeURL, error)
	GetEpisodeURL(ctx context.Context, dramaID int64, episodeNum int32) (*EpisodeURL, error)

	GetTagIDs(ctx context.Context, dramaID int64) ([]int64, error)

	// ListUsedTagIDs 取 drama 在用题材标签 (去重 tag_id)。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)
	// ListUsedCountries 取 drama 在用地区 (去重 country code)。
	ListUsedCountries(ctx context.Context) ([]string, error)
	// ListUsedX 取主表筛选维度在用值 (去重), 喂前端筛选下拉。
	ListUsedTypes(ctx context.Context) ([]string, error)
	ListUsedYears(ctx context.Context) ([]string, error)

	IncrementViewCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error
}

type service struct {
	repo       Repository
	urlBuilder *shared.URLBuilder
}

// NewService 工厂构造, 依赖注入 repo + urlBuilder, 由 register.go 装配。
func NewService(repo Repository, urlBuilder *shared.URLBuilder) Service {
	return &service{
		repo:       repo,
		urlBuilder: urlBuilder,
	}
}

// ============ 单条 / 批量 ============

func (s *service) GetByID(ctx context.Context, id int64) (*DramaDetail, error) {
	d, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}
	s.enrichCoverURL(d)

	// drama 无 episodes 子表, 按 total_episodes 动态生成 URL 列表
	episodes := s.generateEpisodeURLs(d)

	tagIDs, err := s.repo.ListTagIDsByDramaID(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := &DramaDetail{
		Drama:    d,
		Episodes: episodes,
		TagIDs:   tagIDs,
	}
	return detail, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Drama, error) {
	items, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, d := range items {
		s.enrichCoverURL(d)
	}
	return items, nil
}

// ============ 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByType(ctx context.Context, dramaType string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.ListByType(ctx, dramaType, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByCountry(ctx context.Context, country string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.ListByCountry(ctx, country, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.ListByYear(ctx, year, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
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

	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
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
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.Query(ctx, f, offset, limit)
	}
	return s.paginate(ctx, page, pageSize, fetchFn)
}

// ListByFilter 4 种组合:
//   - 仅 country         → ListByCountry
//   - 仅 tags            → ListByTags
//   - 都没有             → ListAll
//   - 同时 country+tag   → repo.ListByCountryAndTags
func (s *service) ListByFilter(ctx context.Context, country string, tagIDs []int64, page, pageSize int) (*Page, error) {
	hasCountry := country != ""
	hasTags := len(tagIDs) > 0

	switch {
	case hasCountry && !hasTags:
		return s.ListByCountry(ctx, country, page, pageSize)
	case !hasCountry && hasTags:
		return s.ListByTags(ctx, tagIDs, page, pageSize)
	case !hasCountry && !hasTags:
		return s.ListAll(ctx, page, pageSize)
	}

	fetchFn := func(ctx context.Context, offset, limit int) ([]*Drama, int64, error) {
		return s.repo.ListByCountryAndTags(ctx, country, tagIDs, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ============ 集数 URL ============

func (s *service) ListEpisodeURLs(ctx context.Context, dramaID int64) ([]*EpisodeURL, error) {
	d, err := s.repo.GetByID(ctx, dramaID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}

	urls := s.generateEpisodeURLs(d)
	return urls, nil
}

func (s *service) GetEpisodeURL(ctx context.Context, dramaID int64, episodeNum int32) (*EpisodeURL, error) {
	d, err := s.repo.GetByID(ctx, dramaID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}
	if episodeNum < 1 || episodeNum > d.TotalEpisodes {
		return nil, nil // 集数越界, 按"找不到"处理
	}

	url := &EpisodeURL{
		EpisodeNum: episodeNum,
		URL:        s.urlBuilder.BuildMultiEpisodeURL(d.MediaFolder, d.MediaFormat, episodeNum),
	}
	return url, nil
}

// ============ 关联查询 (Tag ID) ============

func (s *service) GetTagIDs(ctx context.Context, dramaID int64) ([]int64, error) {
	return s.repo.ListTagIDsByDramaID(ctx, dramaID)
}

// ListUsedTagIDs 取 drama 在用题材标签 (去重)。透传 repo。
func (s *service) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListUsedTagIDs(ctx)
}

// ListUsedCountries 取 drama 在用地区 (去重 country code)。透传 repo。
func (s *service) ListUsedCountries(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedCountries(ctx)
}

// ListUsedX 透传 repo, 取主表筛选维度在用值。
func (s *service) ListUsedTypes(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedTypes(ctx)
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

// listFn 是分页查询的闭包签名, 让 paginate 复用 8 个 List 方法的样板代码。
type listFn func(ctx context.Context, offset, limit int) ([]*Drama, int64, error)

// paginate 是分页通用模板。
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

	for _, d := range items {
		s.enrichCoverURL(d)
	}

	result := &Page{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	return result, nil
}

// generateEpisodeURLs 按 total_episodes 数值动态生成集数 URL 列表。
// drama 无 drama_episodes 子表, 跟 anime 的 toEpisodeViews (查表) 路径不同。
// 性能优势: 零 DB 调用, 纯 CPU 计算。
func (s *service) generateEpisodeURLs(d *Drama) []*EpisodeURL {
	if d == nil || d.TotalEpisodes < 1 {
		return nil
	}

	urls := make([]*EpisodeURL, d.TotalEpisodes)
	for i := int32(1); i <= d.TotalEpisodes; i++ {
		urls[i-1] = &EpisodeURL{
			EpisodeNum: i,
			URL:        s.urlBuilder.BuildMultiEpisodeURL(d.MediaFolder, d.MediaFormat, i),
		}
	}
	return urls
}

// enrichCoverURL 就地替换 d.CoverURL 为含 CDN 域名的完整 URL。
func (s *service) enrichCoverURL(d *Drama) {
	if d == nil {
		return
	}
	d.CoverURL = s.urlBuilder.BuildCoverURL(d.CoverURL)
}
