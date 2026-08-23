package av

import (
	"context"
	"fmt"

	"github.com/bukahou/geass-v3/internal/media/shared"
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
	ListByActress(ctx context.Context, actress string, page, pageSize int) (*Page, error)
	ListByMaker(ctx context.Context, maker string, page, pageSize int) (*Page, error)
	ListByYear(ctx context.Context, year string, page, pageSize int) (*Page, error)

	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*Page, error)

	ListByTags(ctx context.Context, tagIDs []int64, page, pageSize int) (*Page, error)

	// Query 全维度可组合筛选 (重构统一入口)。
	Query(ctx context.Context, f QueryFilter, page, pageSize int) (*Page, error)

	GetURL(ctx context.Context, id int64) (string, error)
	GetTagIDs(ctx context.Context, avID int64) ([]int64, error)

	// ListUsedTagIDs 取 av 在用题材标签 (去重 tag_id)。
	ListUsedTagIDs(ctx context.Context) ([]int64, error)
	// ListActresses 取 av 演员列表 (去重)。
	ListActresses(ctx context.Context) ([]string, error)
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

func (s *service) ListByActress(ctx context.Context, actress string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByActress(ctx, actress, offset, limit)
	}

	result, err := s.paginate(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByMaker(ctx context.Context, maker string, page, pageSize int) (*Page, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*AV, int64, error) {
		return s.repo.ListByMaker(ctx, maker, offset, limit)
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

func (s *service) GetTagIDs(ctx context.Context, avID int64) ([]int64, error) {
	return s.repo.ListTagIDsByAVID(ctx, avID)
}

// ListUsedTagIDs 取 av 在用题材标签 (去重)。透传 repo。
func (s *service) ListUsedTagIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListUsedTagIDs(ctx)
}

// ListActresses 取 av 演员列表 (去重)。透传 repo。
func (s *service) ListActresses(ctx context.Context) ([]string, error) {
	return s.repo.ListActresses(ctx)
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
		StillURLs: stillURLs(s.urlBuilder, a.MediaFolder, a.StillsCount),
	}
	return detail, nil
}

// stillURLs 按剧照张数展开成完整 URL 列表。
//
// 路径约定 <folder>stills/jp-{1..N}.jpg 只在这里 (读) 与转码脚本 (写) 两处出现;
// 前端只消费成品 URL, 不知道也不该知道这条约定 (CLAUDE.md #11: 媒体 URL 一律后端拼接)。
// count <= 0 或 folder 为空时返回空切片而非 nil, 让 mapper 稳定输出 [] 而不是 null。
func stillURLs(b *shared.URLBuilder, folder string, count int32) []string {
	if count <= 0 || folder == "" {
		return []string{}
	}
	urls := make([]string, 0, count)
	for i := int32(1); i <= count; i++ {
		urls = append(urls, b.BuildFolderFileURL(folder, fmt.Sprintf("stills/jp-%d.jpg", i)))
	}
	return urls
}

func (s *service) enrichCoverURL(a *AV) {
	if a == nil {
		return
	}
	a.CoverURL = s.urlBuilder.BuildCoverURL(a.CoverURL)
}

// buildURL: av 是单集型, 用 BuildSingleEpisodeURL (无 episode_num)。
func (s *service) buildURL(a *AV) string {
	if a == nil {
		return ""
	}
	return s.urlBuilder.BuildSingleEpisodeURL(a.MediaFolder, a.MediaFormat)
}
