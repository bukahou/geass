package music

import (
	"context"
	"time"

	"github.com/bukahou/geass/internal/media/shared"
)

// AlbumView 是专辑 + 派生字段 (封面完整 URL 由 service 拼)。
type AlbumView struct {
	*MusicAlbum
	CoverURL string
}

// SongView 是歌曲 + 派生字段: 播放 URL、出处 (可能多张)、封面 (取自出处的专辑)。
type SongView struct {
	*MusicSong
	URL      string
	CoverURL string
	Albums   []AlbumRefRow
	// ReleaseDate / DatePrecision 借自 Albums 里发行日最早的那张; 都没有日期时为 nil / 空串。
	ReleaseDate   *time.Time
	DatePrecision string
}

type AlbumPage struct {
	Items    []*AlbumView
	Total    int64
	Page     int
	PageSize int
}

type SongPage struct {
	Items    []*SongView
	Total    int64
	Page     int
	PageSize int
}

// Service 是音乐的业务层。
type Service interface {
	GetAlbum(ctx context.Context, id int64) (*AlbumView, []*SongView, error)
	ListAlbumsByIDs(ctx context.Context, ids []int64) ([]*AlbumView, error)
	ListAlbumsByOrder(ctx context.Context, group AlbumGroup, page, pageSize int) (*AlbumPage, error)
	ListAlbumsByArtist(ctx context.Context, artist string, group AlbumGroup, page, pageSize int) (*AlbumPage, error)
	ListAlbumsByCategory(ctx context.Context, category string, page, pageSize int) (*AlbumPage, error)
	SearchAlbums(ctx context.Context, keyword string, page, pageSize int) (*AlbumPage, error)
	RandomAlbums(ctx context.Context, category string, limit int) ([]*AlbumView, error)
	ListArtists(ctx context.Context, name string, limit int) ([]*ArtistView, error)

	GetSong(ctx context.Context, id int64) (*SongView, error)
	ListSongs(ctx context.Context, page, pageSize int) (*SongPage, error)
	ListSongsByRelease(ctx context.Context, page, pageSize int) (*SongPage, error)
	ListSongsByArtist(ctx context.Context, artist string, page, pageSize int) (*SongPage, error)
	SearchSongs(ctx context.Context, keyword string, page, pageSize int) (*SongPage, error)
	RandomSongs(ctx context.Context, limit int) ([]*SongView, error)
}

type service struct {
	repo       Repository
	urlBuilder *shared.URLBuilder
}

func NewService(repo Repository, urlBuilder *shared.URLBuilder) Service {
	return &service{repo: repo, urlBuilder: urlBuilder}
}

// ============ 专辑 ============

func (s *service) GetAlbum(ctx context.Context, id int64) (*AlbumView, []*SongView, error) {
	a, err := s.repo.GetAlbumByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	songs, err := s.repo.ListSongsByAlbumID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	views, err := s.songViews(ctx, songs)
	if err != nil {
		return nil, nil, err
	}
	return s.albumView(a), views, nil
}

// totalDurationOf 各首时长相加 (秒); 一首都没有、或有一首的时长未知 (0) 时为 nil。
func totalDurationOf(songs []*SongView) *int32 {
	if len(songs) == 0 {
		return nil
	}
	var total int32
	for _, s := range songs {
		if s.Duration <= 0 {
			return nil
		}
		total += s.Duration
	}
	return &total
}

func (s *service) ListAlbumsByIDs(ctx context.Context, ids []int64) ([]*AlbumView, error) {
	items, err := s.repo.ListAlbumsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*AlbumView, 0, len(items))
	for _, a := range items {
		out = append(out, s.albumView(a))
	}
	return out, nil
}

func (s *service) ListAlbumsByOrder(ctx context.Context, group AlbumGroup, page, pageSize int) (*AlbumPage, error) {
	return s.albumPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicAlbum, int64, error) {
		return s.repo.ListAlbumsByOrder(ctx, group, offset, limit)
	})
}

func (s *service) ListAlbumsByArtist(ctx context.Context, artist string, group AlbumGroup, page, pageSize int) (*AlbumPage, error) {
	return s.albumPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicAlbum, int64, error) {
		return s.repo.ListAlbumsByArtist(ctx, artist, group, offset, limit)
	})
}

func (s *service) ListAlbumsByCategory(ctx context.Context, category string, page, pageSize int) (*AlbumPage, error) {
	return s.albumPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicAlbum, int64, error) {
		return s.repo.ListAlbumsByCategory(ctx, category, offset, limit)
	})
}

func (s *service) SearchAlbums(ctx context.Context, keyword string, page, pageSize int) (*AlbumPage, error) {
	return s.albumPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicAlbum, int64, error) {
		return s.repo.SearchAlbums(ctx, keyword, offset, limit)
	})
}

func (s *service) RandomAlbums(ctx context.Context, category string, limit int) ([]*AlbumView, error) {
	items, err := s.repo.RandomAlbums(ctx, category, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*AlbumView, 0, len(items))
	for _, a := range items {
		out = append(out, s.albumView(a))
	}
	return out, nil
}

// ArtistView 歌手目录的一位 (封面已拼成完整 URL)。
type ArtistView struct {
	ID         int64
	Name       string
	AlbumCount int
	// CoverURL 空串 = 他的专辑都没有封面, 客户端画占位
	CoverURL string
	// SongCount 他作为主歌手的歌曲数; FirstYear / LastYear 为 0 = 不知道; Country 空串 = 不知道。
	SongCount           int
	FirstYear, LastYear int
	Country             string
}

// artistLimit 缺省 50, 上限 200 —— 目前库里 7 位, 上限只是防御, 不是分页的替代。
func artistLimit(limit int) int {
	switch {
	case limit < 1:
		return 50
	case limit > 200:
		return 200
	}
	return limit
}

func (s *service) ListArtists(ctx context.Context, name string, limit int) ([]*ArtistView, error) {
	rows, err := s.repo.ListArtists(ctx, name, artistLimit(limit))
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	covers, err := s.repo.LatestCoverPaths(ctx, ids)
	if err != nil {
		return nil, err
	}
	songs, err := s.repo.SongCountsByArtist(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*ArtistView, 0, len(rows))
	for _, r := range rows {
		out = append(out, &ArtistView{
			ID: r.ID, Name: r.Name, AlbumCount: r.AlbumCount,
			// ⭐ 拼 URL 唯一来源是 URLBuilder; 路径为空时它返回空串
			CoverURL:  s.urlBuilder.BuildCoverURL(covers[r.ID]),
			SongCount: songs[r.ID],
			FirstYear: r.FirstYear, LastYear: r.LastYear, Country: r.Country,
		})
	}
	return out, nil
}

// ============ 歌曲 ============

func (s *service) GetSong(ctx context.Context, id int64) (*SongView, error) {
	song, err := s.repo.GetSongByID(ctx, id)
	if err != nil {
		return nil, err
	}
	views, err := s.songViews(ctx, []*MusicSong{song}) // 一首进、一首出
	if err != nil {
		return nil, err
	}
	return views[0], nil
}

func (s *service) ListSongs(ctx context.Context, page, pageSize int) (*SongPage, error) {
	return s.songPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicSong, int64, error) {
		return s.repo.ListSongs(ctx, offset, limit)
	})
}

func (s *service) ListSongsByRelease(ctx context.Context, page, pageSize int) (*SongPage, error) {
	return s.songPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicSong, int64, error) {
		return s.repo.ListSongsByRelease(ctx, offset, limit)
	})
}

func (s *service) ListSongsByArtist(ctx context.Context, artist string, page, pageSize int) (*SongPage, error) {
	return s.songPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicSong, int64, error) {
		return s.repo.ListSongsByArtist(ctx, artist, offset, limit)
	})
}

func (s *service) SearchSongs(ctx context.Context, keyword string, page, pageSize int) (*SongPage, error) {
	return s.songPage(ctx, page, pageSize, func(offset, limit int) ([]*MusicSong, int64, error) {
		return s.repo.SearchSongs(ctx, keyword, offset, limit)
	})
}

func (s *service) RandomSongs(ctx context.Context, limit int) ([]*SongView, error) {
	items, err := s.repo.RandomSongs(ctx, limit)
	if err != nil {
		return nil, err
	}
	return s.songViews(ctx, items)
}

// ============ 内部 ============

func (s *service) albumView(a *MusicAlbum) *AlbumView {
	if a == nil {
		return nil
	}
	// ⭐ cover_path 为空时 BuildCoverURL 返回空串 —— 契约约定空串 = 这张没有封面。
	return &AlbumView{MusicAlbum: a, CoverURL: s.urlBuilder.BuildCoverURL(a.CoverPath)}
}

// songViews 批量补齐派生字段。⭐ 出处一次性批量取, ⛔ 不在循环里逐首查。
func (s *service) songViews(ctx context.Context, songs []*MusicSong) ([]*SongView, error) {
	if len(songs) == 0 {
		return []*SongView{}, nil
	}
	ids := make([]int64, 0, len(songs))
	for _, x := range songs {
		ids = append(ids, x.ID)
	}
	refs, err := s.repo.ListAlbumRefsBySongIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*SongView, 0, len(songs))
	for _, x := range songs {
		v := &SongView{
			MusicSong: x,
			URL:       s.urlBuilder.BuildCoverURL(x.AudioPath),
			Albums:    refs[x.ID],
		}
		// 封面取第一张出处专辑的; 那张没有封面就是空串 (24 首如此)。
		if len(v.Albums) > 0 {
			v.CoverURL = s.urlBuilder.BuildCoverURL(v.Albums[0].CoverPath)
		}
		v.ReleaseDate, v.DatePrecision = earliestRelease(v.Albums)
		out = append(out, v)
	}
	return out, nil
}

func (s *service) albumPage(ctx context.Context, page, pageSize int, fn func(offset, limit int) ([]*MusicAlbum, int64, error)) (*AlbumPage, error) {
	page, pageSize = normalizePage(page, pageSize)
	items, total, err := fn((page-1)*pageSize, pageSize)
	if err != nil {
		return nil, err
	}
	views := make([]*AlbumView, 0, len(items))
	for _, a := range items {
		views = append(views, s.albumView(a))
	}
	return &AlbumPage{Items: views, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *service) songPage(ctx context.Context, page, pageSize int, fn func(offset, limit int) ([]*MusicSong, int64, error)) (*SongPage, error) {
	page, pageSize = normalizePage(page, pageSize)
	items, total, err := fn((page-1)*pageSize, pageSize)
	if err != nil {
		return nil, err
	}
	views, err := s.songViews(ctx, items)
	if err != nil {
		return nil, err
	}
	return &SongPage{Items: views, Total: total, Page: page, PageSize: pageSize}, nil
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	return page, pageSize
}

// earliestRelease 取出处专辑里发行日最早的那张的日期与精度 —— 歌曲的"发行日"。
//
// ⭐ 与 ListSongsByRelease 的 MIN(release_date) 是同一个口径: 列表按它排, 卡片显示它,
// ⛔ 两边不一致的话, 用户会看到"按发布日排"却日期不按顺序。
// 没有任何一张带日期时返回 (nil, "")。
func earliestRelease(albums []AlbumRefRow) (*time.Time, string) {
	var best *time.Time
	precision := ""
	for i := range albums {
		d := albums[i].ReleaseDate
		if d == nil {
			continue
		}
		if best == nil || d.Before(*best) {
			best, precision = d, albums[i].DatePrecision
		}
	}
	return best, precision
}
