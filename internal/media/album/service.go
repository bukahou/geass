package album

import (
	"context"

	"github.com/bukahou/geass-v3/internal/media/shared"
)

// TrackView 是带 URL 的曲目视图 (URL = file_path enrich 后)。
type TrackView struct {
	*Track
	URL string
}

// AlbumDetail = 专辑 + 完整曲目列表 (业务核心视图)。
type AlbumDetail struct {
	*Album
	Tracks []*TrackView
}

// TrackDetail = 单曲 + 所属专辑。
type TrackDetail struct {
	*TrackView
	Album *Album
}

type AlbumPage struct {
	Items    []*Album
	Total    int64
	Page     int
	PageSize int
}

type TrackPage struct {
	Items    []*TrackView
	Total    int64
	Page     int
	PageSize int
}

// Service: album + track 业务接口 (17 个方法)。
type Service interface {
	// Album 查询
	GetByID(ctx context.Context, id int64) (*AlbumDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Album, error)
	ListAll(ctx context.Context, page, pageSize int) (*AlbumPage, error)
	ListByCategory(ctx context.Context, category string, page, pageSize int) (*AlbumPage, error)
	// ListUsedCategories 取在用分类 (去重), 喂前端筛选下拉。
	ListUsedCategories(ctx context.Context) ([]string, error)
	// Query 可组合筛选 (重构统一入口)。
	Query(ctx context.Context, f QueryFilter, page, pageSize int) (*AlbumPage, error)
	SearchByArtist(ctx context.Context, artist string, page, pageSize int) (*AlbumPage, error)
	SearchByTitle(ctx context.Context, title string, page, pageSize int) (*AlbumPage, error)
	ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*AlbumPage, error)
	RandomAlbums(ctx context.Context, limit int) ([]*Album, error)

	// Album 统计
	IncrementPlayCount(ctx context.Context, id int64) error
	IncrementFavoriteCount(ctx context.Context, id int64) error
	DecrementFavoriteCount(ctx context.Context, id int64) error

	// Track 查询
	GetTrackByID(ctx context.Context, id int64) (*TrackDetail, error)
	ListTracksByAlbumID(ctx context.Context, albumID int64) ([]*TrackView, error)
	SearchTracksByTitle(ctx context.Context, title string, page, pageSize int) (*TrackPage, error)
	RandomTracks(ctx context.Context, limit int) ([]*TrackView, error)

	// Track 统计
	IncrementTrackPlayCount(ctx context.Context, id int64) error
	IncrementTrackFavoriteCount(ctx context.Context, id int64) error
	DecrementTrackFavoriteCount(ctx context.Context, id int64) error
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

// ============ Album: 单条 / 批量 ============

func (s *service) GetByID(ctx context.Context, id int64) (*AlbumDetail, error) {
	a, err := s.repo.GetAlbumByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}
	s.enrichAlbumCover(a)

	tracks, err := s.repo.ListTracksByAlbumID(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := &AlbumDetail{
		Album:  a,
		Tracks: s.toTrackViews(tracks),
	}
	return detail, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Album, error) {
	items, err := s.repo.ListAlbumsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, a := range items {
		s.enrichAlbumCover(a)
	}
	return items, nil
}

// ============ Album: 分页列表 ============

func (s *service) ListAll(ctx context.Context, page, pageSize int) (*AlbumPage, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
		return s.repo.ListAlbums(ctx, offset, limit)
	}

	result, err := s.paginateAlbums(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByCategory(ctx context.Context, category string, page, pageSize int) (*AlbumPage, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
		return s.repo.ListAlbumsByCategory(ctx, category, offset, limit)
	}

	result, err := s.paginateAlbums(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ListUsedCategories 取在用分类 (去重)。透传 repo。
func (s *service) ListUsedCategories(ctx context.Context) ([]string, error) {
	return s.repo.ListUsedCategories(ctx)
}

// Query 可组合筛选: 透传 filter 给 repo 动态拼 WHERE, 走统一分页。
func (s *service) Query(ctx context.Context, f QueryFilter, page, pageSize int) (*AlbumPage, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
		return s.repo.Query(ctx, f, offset, limit)
	}
	return s.paginateAlbums(ctx, page, pageSize, fetchFn)
}

func (s *service) SearchByArtist(ctx context.Context, artist string, page, pageSize int) (*AlbumPage, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
		return s.repo.SearchAlbumsByArtist(ctx, artist, offset, limit)
	}

	result, err := s.paginateAlbums(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) SearchByTitle(ctx context.Context, title string, page, pageSize int) (*AlbumPage, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
		return s.repo.SearchAlbumsByTitle(ctx, title, offset, limit)
	}

	result, err := s.paginateAlbums(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, page, pageSize int) (*AlbumPage, error) {
	fetchFn := func(ctx context.Context, offset, limit int) ([]*Album, int64, error) {
		return s.repo.ListAlbumsByOrder(ctx, orderBy, offset, limit)
	}

	result, err := s.paginateAlbums(ctx, page, pageSize, fetchFn)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) RandomAlbums(ctx context.Context, limit int) ([]*Album, error) {
	items, err := s.repo.RandomAlbums(ctx, limit)
	if err != nil {
		return nil, err
	}

	for _, a := range items {
		s.enrichAlbumCover(a)
	}
	return items, nil
}

// ============ Album: 统计变更 (直接透传 repo) ============

func (s *service) IncrementPlayCount(ctx context.Context, id int64) error {
	return s.repo.IncrementAlbumPlayCount(ctx, id)
}

func (s *service) IncrementFavoriteCount(ctx context.Context, id int64) error {
	return s.repo.IncrementAlbumFavoriteCount(ctx, id)
}

func (s *service) DecrementFavoriteCount(ctx context.Context, id int64) error {
	return s.repo.DecrementAlbumFavoriteCount(ctx, id)
}

// ============ Track: 单条 / 列表 ============

func (s *service) GetTrackByID(ctx context.Context, id int64) (*TrackDetail, error) {
	t, err := s.repo.GetTrackByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}

	a, err := s.repo.GetAlbumByID(ctx, t.AlbumID)
	if err != nil {
		return nil, err
	}
	if a != nil {
		s.enrichAlbumCover(a)
	}

	detail := &TrackDetail{
		TrackView: s.toTrackView(t),
		Album:     a,
	}
	return detail, nil
}

func (s *service) ListTracksByAlbumID(ctx context.Context, albumID int64) ([]*TrackView, error) {
	items, err := s.repo.ListTracksByAlbumID(ctx, albumID)
	if err != nil {
		return nil, err
	}

	views := s.toTrackViews(items)
	return views, nil
}

// ============ Track: 分页列表 ============

func (s *service) SearchTracksByTitle(ctx context.Context, title string, page, pageSize int) (*TrackPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	offset := (page - 1) * pageSize

	items, total, err := s.repo.SearchTracksByTitle(ctx, title, offset, pageSize)
	if err != nil {
		return nil, err
	}

	result := &TrackPage{
		Items:    s.toTrackViews(items),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	return result, nil
}

func (s *service) RandomTracks(ctx context.Context, limit int) ([]*TrackView, error) {
	items, err := s.repo.RandomTracks(ctx, limit)
	if err != nil {
		return nil, err
	}

	views := s.toTrackViews(items)
	return views, nil
}

// ============ Track: 统计变更 (直接透传 repo) ============

func (s *service) IncrementTrackPlayCount(ctx context.Context, id int64) error {
	return s.repo.IncrementTrackPlayCount(ctx, id)
}

func (s *service) IncrementTrackFavoriteCount(ctx context.Context, id int64) error {
	return s.repo.IncrementTrackFavoriteCount(ctx, id)
}

func (s *service) DecrementTrackFavoriteCount(ctx context.Context, id int64) error {
	return s.repo.DecrementTrackFavoriteCount(ctx, id)
}

// ============ 内部辅助 ============

type listAlbumsFn func(ctx context.Context, offset, limit int) ([]*Album, int64, error)

func (s *service) paginateAlbums(ctx context.Context, page, pageSize int, fn listAlbumsFn) (*AlbumPage, error) {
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
		s.enrichAlbumCover(a)
	}

	result := &AlbumPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	return result, nil
}

// enrichAlbumCover: album cover URL 复用 BuildCoverURL。
func (s *service) enrichAlbumCover(a *Album) {
	if a == nil {
		return
	}
	a.CoverURL = s.urlBuilder.BuildCoverURL(a.CoverURL)
}

// toTrackView: 单 track → TrackView (URL = file_path enrich 后)。
// 用 BuildCoverURL 复用 (语义对齐: 都是"相对资源路径 + CDN 前缀")。
func (s *service) toTrackView(t *Track) *TrackView {
	if t == nil {
		return nil
	}
	return &TrackView{
		Track: t,
		URL:   s.urlBuilder.BuildCoverURL(t.FilePath),
	}
}

func (s *service) toTrackViews(items []*Track) []*TrackView {
	views := make([]*TrackView, len(items))
	for i, t := range items {
		views[i] = s.toTrackView(t)
	}
	return views
}
