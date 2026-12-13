package anime

import (
	"context"

	"github.com/bukahou/geass/internal/media/shared"
)

// AnimeDetail 是 anime 的"详情视图", 含主体 + 子表 episodes + 关联 tag IDs。
// 用于详情页 (GetDetail), 列表场景用 *Anime 即可。
//
// 嵌入 *Anime 而非 Anime: 节省字段复制, 同时 AnimeDetail.ID / Title 等
// 父字段都可以直接访问。
type AnimeDetail struct {
	*Anime
	Episodes []*EpisodeView
	TagIDs   []int64
}

// EpisodeView 是单集的对外视图, 在 Episode 基础上增加可播放 URL。
// URL 由 service 通过 URLBuilder 拼接 (含 CDN 域名), 前端可直接使用。
type EpisodeView struct {
	*Episode
	URL string
}

// Page 是分页列表的统一返回结构, 跟 Java 旧版的 PageResponse 对齐。
type Page struct {
	Items    []*Anime
	Total    int64
	Page     int
	PageSize int
}

// Service 是 anime 资源的业务层接口。
//
// 与 Repository 的区别:
//   - 增加 URL enrich (CoverURL 替换为完整 CDN URL, Episode 增加 URL 字段)。
//   - 分页方法接收 (page, pageSize) 而非 (offset, limit), 内部转换。
//   - 增加业务边界处理 (ListByTags 的 0/1/N 边界)。
//   - 一个方法对应未来 proto 中的一个 RPC (Spec-first 哲学)。
type Service interface {
	// GetByID 按 ID 取详情, 含 episodes (带播放 URL) + tag IDs。
	GetByID(ctx context.Context, id int64) (*AnimeDetail, error)

	// ListByIDs 批量取主体 (轻量, 不含 episodes/tags),
	// 给 gateway/history/favorite 拼装列表项时用。
	ListByIDs(ctx context.Context, ids []int64) ([]*Anime, error)

	ListAll(ctx context.Context, page, pageSize int) (*Page, error)
	ListByType(ctx context.Context, animeType string, page, pageSize int) (*Page, error)
	ListByStudio(ctx context.Context, studio string, page, pageSize int) (*Page, error)
	ListBySeason(ctx context.Context, season string, page, pageSize int) (*Page, error)
	ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error)

	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)

	// ListByTag 单 tag 查询, 内部复用 ListByTags 避免重复实现。
	ListByTag(ctx context.Context, tagID int64, page, pageSize int) (*Page, error)

	// ListByTags 多 tag AND 语义 (必须同时拥有所有指定 tag)。
	// tagIDs 空时降级为 ListAll。
	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	// Query 全维度可组合筛选 (重构统一入口): 透传 QueryFilter 给 repo 动态拼 WHERE。
	Query(ctx context.Context, f QueryFilter, page, pageSize int) (*Page, error)

	GetEpisodes(ctx context.Context, animeID int64) ([]*EpisodeView, error)

	// ListUsedTagIDs 取所有 anime 在用的 tag_id (去重), 用于"在用标签"筛选器。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)

	// ListUsedTagCounts 在用标签 + 作品数 (count 倒序) + 配图完整 URL。
	ListUsedTagCounts(ctx context.Context, limit int) ([]shared.TagCountImage, error)

	// ListReleaseYearCounts 各发行年份的作品数 (年份升序)。无业务处理, 透传 repo。
	ListReleaseYearCounts(ctx context.Context) ([]shared.YearCount, error)

	// ListTopStudios 作品最多的几个工作室 + 配图完整 URL; limit <= 0 时取 topStudiosDefault 个。
	ListTopStudios(ctx context.Context, limit int, order shared.FacetOrder) ([]StudioCount, error)

	ListUsedSeasons(ctx context.Context) ([]SeasonCount, error)
	ListUsedYears(ctx context.Context) ([]string, error)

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

// NewService 工厂构造, 依赖注入 repo + urlBuilder, 由 register.go 装配。
func NewService(repo Repository, urlBuilder *shared.URLBuilder) Service {
	return &service{
		repo:       repo,
		urlBuilder: urlBuilder,
	}
}

// ============ 单条 / 批量 ============

func (s *service) GetByID(ctx context.Context, id int64) (*AnimeDetail, error) {
	a, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}
	s.enrichCoverURL(a)

	episodes, err := s.repo.ListEpisodesByAnimeID(ctx, id)
	if err != nil {
		return nil, err
	}

	tagIDs, err := s.repo.ListTagIDsByAnimeID(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := &AnimeDetail{
		Anime:    a,
		Episodes: s.toEpisodeViews(a, episodes),
		TagIDs:   tagIDs,
	}
	return detail, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Anime, error) {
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
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListAll(ctx, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByType(ctx context.Context, animeType string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListByType(ctx, animeType, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByStudio(ctx context.Context, studio string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListByStudio(ctx, studio, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListBySeason(ctx context.Context, season string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListBySeason(ctx, season, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListByYear(ctx, year, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ============ Tag 筛选 ============

func (s *service) ListByTag(ctx context.Context, tagID int64, page, pageSize int) (*Page, error) {
	return s.ListByTags(ctx, []int64{tagID}, page, pageSize)
}

func (s *service) ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error) {
	if len(tagIDs) == 0 {
		return s.ListAll(ctx, page, pageSize)
	}

	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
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
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.Query(ctx, f, offset, limit)
	}
	return s.paginate(ctx, page, pageSize, fetchFn)
}

// ============ 子表查询 (Episode) ============

func (s *service) GetEpisodes(ctx context.Context, animeID int64) ([]*EpisodeView, error) {
	// 必须先查 anime 拿 MediaFolder / MediaFormat 才能为每集拼 URL。
	a, err := s.repo.GetByID(ctx, animeID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}

	episodes, err := s.repo.ListEpisodesByAnimeID(ctx, animeID)
	if err != nil {
		return nil, err
	}

	views := s.toEpisodeViews(a, episodes)
	return views, nil
}

// ============ 关联查询 (Tag ID) ============

// ListUsedTagIDs 取所有 anime 在用的 tag_id (去重)。无业务处理, 透传 repo。
func (s *service) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListUsedTagIDs(ctx)
}

func (s *service) ListUsedSeasons(ctx context.Context) ([]SeasonCount, error) {
	return s.repo.ListUsedSeasons(ctx)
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

// listFn 是分页查询的闭包签名, 让 paginate 复用 11 个 List 方法的样板代码。
type listFn func(ctx context.Context, offset, limit int) ([]*Anime, int64, error)

// paginate 是分页通用模板:
//  1. 修正非法 page / pageSize 默认值
//  2. 计算 offset
//  3. 调用 fn 取分页数据
//  4. 对每条 anime 做 CDN URL enrich
//  5. 拼装 Page 返回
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

// toEpisodeViews 把 DB 取出的 episode 列表转成带 URL 的视图。
// 需要 anime (含 MediaFolder / MediaFormat) 才能拼 URL。
func (s *service) toEpisodeViews(a *Anime, episodes []*Episode) []*EpisodeView {
	views := make([]*EpisodeView, len(episodes))
	for i, e := range episodes {
		views[i] = &EpisodeView{
			Episode: e,
			URL:     s.buildEpisodeURL(a, e.EpisodeNum),
		}
	}
	return views
}

// enrichCoverURL 就地替换 a.CoverURL 为含 CDN 域名的完整 URL。
// 若 CoverURL 已是 http(s):// 则保留不动 (URLBuilder 内部处理)。
func (s *service) enrichCoverURL(a *Anime) {
	if a == nil {
		return
	}
	a.CoverURL = s.urlBuilder.BuildCoverURL(a.CoverURL)
}

// buildEpisodeURL 拼接某集的完整可播放 URL。
// anime 是"每集一个文件夹"型, 用 MultiEpisodeURL (区别于 uraanime / av 的 SingleEpisodeURL)。
func (s *service) buildEpisodeURL(a *Anime, episodeNum int32) string {
	if a == nil {
		return ""
	}
	return s.urlBuilder.BuildMultiEpisodeURL(a.MediaFolder, a.MediaFormat, episodeNum)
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

// topStudiosDefault 是 ListTopStudios 未给 limit 时取的个数 (proto 约定 <=0 按 8)。
const topStudiosDefault = 8

// ListTopStudios 见接口注释。
func (s *service) ListTopStudios(ctx context.Context, limit int, order shared.FacetOrder) ([]StudioCount, error) {
	if limit <= 0 {
		limit = topStudiosDefault
	}
	rows, err := s.repo.ListTopStudios(ctx, limit, order)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Image = s.urlBuilder.BuildCoverURL(rows[i].Image)
	}
	return rows, nil
}

// ============ 组合筛选 ============

// ListByFilter 见接口注释: 先判条件, 再走统一分页。
func (s *service) ListByFilter(ctx context.Context, f shared.Filter, page, pageSize int) (*Page, error) {
	if err := filterSource.Validate(dimColumns, f); err != nil {
		return nil, err
	}
	return s.paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Anime, int64, error) {
		return s.repo.ListByFilter(ctx, f, offset, limit)
	})
}

// GetFilterCounts 透传 repo。
func (s *service) GetFilterCounts(ctx context.Context) (shared.FilterCounts, error) {
	return s.repo.CountFilterOptions(ctx)
}
