package music

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
)

// Repository 封装 music_* 四张表的数据访问。
type Repository interface {
	GetAlbumByID(ctx context.Context, id int64) (*MusicAlbum, error)
	ListAlbumsByIDs(ctx context.Context, ids []int64) ([]*MusicAlbum, error)
	// ListAlbumsByOrder / ListAlbumsByArtist 的 group 是按 album_type 的分组, 零值 = 不分组。
	ListAlbumsByOrder(ctx context.Context, group AlbumGroup, offset, limit int) ([]*MusicAlbum, int64, error)
	ListAlbumsByArtist(ctx context.Context, artist string, group AlbumGroup, offset, limit int) ([]*MusicAlbum, int64, error)
	ListAlbumsByCategory(ctx context.Context, category string, offset, limit int) ([]*MusicAlbum, int64, error)
	SearchAlbums(ctx context.Context, keyword string, offset, limit int) ([]*MusicAlbum, int64, error)
	RandomAlbums(ctx context.Context, category string, limit int) ([]*MusicAlbum, error)

	// ListArtists 歌手目录: 有专辑 (作为主歌手) 的歌手 + 专辑数, 按专辑数倒序。
	// name 非空 = 只要这一位 (本名精确匹配, 与 ListAlbumsByArtist 同一口径); 目录里没有时为空。
	ListArtists(ctx context.Context, name string, limit int) ([]ArtistRow, error)
	// LatestCoverPaths 每位歌手最新一张 (按发行日) 带封面的专辑的封面路径。
	LatestCoverPaths(ctx context.Context, artistIDs []int64) (map[int64]string, error)
	// SongCountsByArtist 每位歌手作为主歌手的歌曲数 (与 ListSongsByArtist 的总数同一口径)。
	SongCountsByArtist(ctx context.Context, artistIDs []int64) (map[int64]int, error)

	GetSongByID(ctx context.Context, id int64) (*MusicSong, error)
	ListSongs(ctx context.Context, offset, limit int) ([]*MusicSong, int64, error)
	// ListSongsByRelease 全部歌曲按所在专辑最早的发行日倒序 (同日 id 倒序, 不在任何专辑里的沉底)。
	ListSongsByRelease(ctx context.Context, offset, limit int) ([]*MusicSong, int64, error)
	ListSongsByArtist(ctx context.Context, artist string, offset, limit int) ([]*MusicSong, int64, error)
	SearchSongs(ctx context.Context, keyword string, offset, limit int) ([]*MusicSong, int64, error)
	RandomSongs(ctx context.Context, limit int) ([]*MusicSong, error)
	ListSongsByAlbumID(ctx context.Context, albumID int64) ([]*MusicSong, error)

	// ListAlbumRefsBySongIDs 一次取一批歌的全部出处 (歌曲列表每行要显示专辑名)。
	// ⛔ 不要在循环里逐首查 —— 一页 20 首就是 20 次往返。
	ListAlbumRefsBySongIDs(ctx context.Context, songIDs []int64) (map[int64][]AlbumRefRow, error)
}

// ArtistRow 是歌手目录的一行 (聚合查询的结果形状, 不对应任何表)。
type ArtistRow struct {
	ID         int64  `gorm:"column:id"`
	Name       string `gorm:"column:name"`
	AlbumCount int    `gorm:"column:album_count"`
	// FirstYear / LastYear 他作为主歌手的专辑里最早 / 最晚的发行年份; 都不知道发行日时为 0。
	FirstYear int `gorm:"column:first_year"`
	LastYear  int `gorm:"column:last_year"`
	// Country ISO 3166-1 地区码; 不知道时为空串。
	Country string `gorm:"column:country"`
}

// AlbumGroup 专辑列表按 album_type 的分组。零值 AlbumGroupAll = 不分组。
type AlbumGroup int

const (
	AlbumGroupAll AlbumGroup = iota
	// AlbumGroupAlbums 只要专辑: album_type = 'album'。
	AlbumGroupAlbums
	// AlbumGroupSingles 其余全部: album_type <> 'album' (单曲 / EP / 合辑 / 原声 / 其它)。
	// ⭐ album_type 是 NOT NULL 的 enum, 所以两组加起来正好是全部。
	AlbumGroupSingles
)

// albumTypeAlbum 是 music_album.album_type 里「专辑」的取值。
const albumTypeAlbum = "album"

// whereAlbumGroup 给专辑查询叠加分组条件。⭐ 分组在 SQL 里做, 每组各自分页、各自计总数 ——
// ⛔ 不取回一页再在内存里拆 (那样一页会少于 pageSize, 而总数还是全部的)。
func whereAlbumGroup(q *gorm.DB, g AlbumGroup) *gorm.DB {
	switch g {
	case AlbumGroupAlbums:
		return q.Where("music_album.album_type = ?", albumTypeAlbum)
	case AlbumGroupSingles:
		return q.Where("music_album.album_type <> ?", albumTypeAlbum)
	}
	return q
}

// AlbumRefRow 是"这首歌收在哪张专辑的第几首" + 那张专辑的封面 (歌曲卡片取它当封面)。
type AlbumRefRow struct {
	SongID    int64  `gorm:"column:song_id"`
	AlbumID   int64  `gorm:"column:album_id"`
	Title     string `gorm:"column:title"`
	Position  int32  `gorm:"column:position"`
	CoverPath string `gorm:"column:cover_path"`
	// 那张专辑的发行日与精度 —— 歌曲借它当自己的发行日 (取最早一张)。
	ReleaseDate   *time.Time `gorm:"column:release_date"`
	DatePrecision string     `gorm:"column:date_precision"`
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// songListColumns 是列表场景取的列 —— ⛔ 【不含 lyrics】。
//
// 歌词是大字段 (一页 20 首就是几十 KB, 而列表根本不显示), 与 anime 那边 OmitDetailOnly 同一个理由。
//
// ⚠️⚠️ 这里【不能用 Omit】: 本包的查询都带 Select("music_song.*, music_artist.name ...") 去
// JOIN 出歌手名, 而 GORM 里【显式 Select 优先于 Omit】—— Omit("lyrics") 会被静默忽略。
// 2026-09-16 实测踩过: 列表 312 首里 310 首带着歌词发出去, 没有任何报错。
// ⇒ 列要一个个写出来。新增列时【必须】同步这里, 否则新列在列表场景里恒为零值。
const songListColumns = `music_song.id, music_song.title, music_song.primary_artist_id,
	music_song.artist_credit, music_song.artist_display, music_song.duration,
	music_song.audio_path, music_song.audio_status, music_song.lyrics_format,
	music_song.play_count, music_song.favorite_count, music_song.mb_recording_id,
	music_song.external_ids, music_song.created_at, music_song.updated_at,
	music_artist.name AS primary_artist_name`

// selectAlbums 所有专辑查询的起点: 带出 primary_artist_name (⛔ 它不是 music_album 的列)。
func (r *repository) selectAlbums(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).
		Model(&MusicAlbum{}).
		Select("music_album.*, music_artist.name AS primary_artist_name").
		Joins("LEFT JOIN music_artist ON music_artist.id = music_album.primary_artist_id")
}

// selectSongs 详情场景: 取全列 (含歌词)。
func (r *repository) selectSongs(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).
		Model(&MusicSong{}).
		Select("music_song.*, music_artist.name AS primary_artist_name").
		Joins("LEFT JOIN music_artist ON music_artist.id = music_song.primary_artist_id")
}

// selectSongsForList 列表场景: ⛔ 不取歌词, 见 songListColumns 的注释。
func (r *repository) selectSongsForList(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).
		Model(&MusicSong{}).
		Select(songListColumns).
		Joins("LEFT JOIN music_artist ON music_artist.id = music_song.primary_artist_id")
}

// ============ 专辑 ============

func (r *repository) GetAlbumByID(ctx context.Context, id int64) (*MusicAlbum, error) {
	var a MusicAlbum
	err := r.selectAlbums(ctx).Where("music_album.id = ?", id).Take(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repository) ListAlbumsByIDs(ctx context.Context, ids []int64) ([]*MusicAlbum, error) {
	if len(ids) == 0 {
		return []*MusicAlbum{}, nil
	}
	var items []*MusicAlbum
	err := r.selectAlbums(ctx).Where("music_album.id IN ?", ids).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ListAlbumsByOrder 最新发行在前。
//
// ⚠️ 第二键 id DESC 是必需的: 只知道年份的专辑全都落在 01-01, 同日密集,
// 没有 tiebreaker 时翻页会跳行或重复。
func (r *repository) ListAlbumsByOrder(ctx context.Context, group AlbumGroup, offset, limit int) ([]*MusicAlbum, int64, error) {
	base := whereAlbumGroup(r.selectAlbums(ctx), group)
	return r.albumPage(base, offset, limit, "music_album.release_date DESC, music_album.id DESC")
}

// ListAlbumsByArtist 按【主歌手本名】精确匹配。
//
// ⚠️ ⛔ 不能拿 artist_display 匹配: 合唱专辑的 display 是「许嵩 & 黄龄」,
// 用它去查会一张都查不到 —— 而那是【200 + 空列表】的静默失败。
func (r *repository) ListAlbumsByArtist(ctx context.Context, artist string, group AlbumGroup, offset, limit int) ([]*MusicAlbum, int64, error) {
	base := whereAlbumGroup(r.selectAlbums(ctx).Where("music_artist.name = ?", artist), group)
	return r.albumPage(base, offset, limit, "music_album.release_date DESC, music_album.id DESC")
}

func (r *repository) ListAlbumsByCategory(ctx context.Context, category string, offset, limit int) ([]*MusicAlbum, int64, error) {
	base := r.selectAlbums(ctx).Where("music_album.category = ?", category)
	return r.albumPage(base, offset, limit, "music_album.release_date DESC, music_album.id DESC")
}

func (r *repository) SearchAlbums(ctx context.Context, keyword string, offset, limit int) ([]*MusicAlbum, int64, error) {
	p := shared.LikeContains(keyword)
	base := r.selectAlbums(ctx).Where("music_album.title LIKE ? OR music_album.artist_display LIKE ?", p, p)
	return r.albumPage(base, offset, limit, "music_album.release_date DESC, music_album.id DESC")
}

// RandomAlbums ORDER BY RAND() —— 122 行的表足够, 与旧实现同一做法。
func (r *repository) RandomAlbums(ctx context.Context, category string, limit int) ([]*MusicAlbum, error) {
	if limit < 1 {
		limit = 10
	}
	q := r.selectAlbums(ctx)
	if category != "" {
		q = q.Where("music_album.category = ?", category)
	}
	var items []*MusicAlbum
	err := q.Order("RAND()").Limit(limit).Find(&items).Error
	return items, err
}

// ============ 歌曲 ============

func (r *repository) GetSongByID(ctx context.Context, id int64) (*MusicSong, error) {
	var s MusicSong
	err := r.selectSongs(ctx).Where("music_song.id = ?", id).Take(&s).Error
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// ListSongs 全部歌曲。
//
// ⭐ 天然按歌去重 —— 本表一首歌一行, 挂几张专辑由 music_album_song 表达。
// ⛔ 不要为了带出专辑名去 JOIN 关联表: 那会让《半城烟沙》这类歌出现两次。
// 出处走 ListAlbumRefsBySongIDs 单独批量取。
func (r *repository) ListSongs(ctx context.Context, offset, limit int) ([]*MusicSong, int64, error) {
	return r.songPage(r.selectSongsForList(ctx), offset, limit, "music_song.id DESC")
}

// ListSongsByRelease 全部歌曲, 按所在专辑【最早】的发行日倒序。
//
// ⭐ 歌曲自己没有日期, 借专辑的; 收在多张专辑里时取最早那张 (首次发行)。
// ⭐ 用 GROUP BY song_id 的派生表 LEFT JOIN —— 每首歌只连出一行, 天然按歌去重,
// ⛔ 不直接 JOIN music_album_song (那会让收在两张专辑里的歌出现两次, 见 ListSongs 的注释)。
// ⛔ 第二键 music_song.id DESC 不可省 (理由见 shared.StableOrder): 同一张专辑的歌发行日全相同。
// 不在任何专辑里的歌 (派生表连不上, song_release 为 NULL) 在 DESC 里自然沉底。
func (r *repository) ListSongsByRelease(ctx context.Context, offset, limit int) ([]*MusicSong, int64, error) {
	firstRelease := r.db.Table("music_album_song").
		Select("music_album_song.song_id, MIN(music_album.release_date) AS song_release").
		Joins("JOIN music_album ON music_album.id = music_album_song.album_id").
		Group("music_album_song.song_id")
	base := r.selectSongsForList(ctx).
		Joins("LEFT JOIN (?) AS sr ON sr.song_id = music_song.id", firstRelease)
	return r.songPage(base, offset, limit, "sr.song_release DESC, music_song.id DESC")
}

func (r *repository) ListSongsByArtist(ctx context.Context, artist string, offset, limit int) ([]*MusicSong, int64, error) {
	base := r.selectSongsForList(ctx).Where("music_artist.name = ?", artist)
	return r.songPage(base, offset, limit, "music_song.id DESC")
}

func (r *repository) SearchSongs(ctx context.Context, keyword string, offset, limit int) ([]*MusicSong, int64, error) {
	p := shared.LikeContains(keyword)
	base := r.selectSongsForList(ctx).Where("music_song.title LIKE ? OR music_song.artist_display LIKE ?", p, p)
	return r.songPage(base, offset, limit, "music_song.id DESC")
}

func (r *repository) RandomSongs(ctx context.Context, limit int) ([]*MusicSong, error) {
	if limit < 1 {
		limit = 10
	}
	var items []*MusicSong
	err := r.selectSongsForList(ctx).Order("RAND()").Limit(limit).Find(&items).Error
	return items, err
}

// ListSongsByAlbumID 专辑曲目, 按 position 升序。⭐ 带歌词 (详情页右栏要用)。
func (r *repository) ListSongsByAlbumID(ctx context.Context, albumID int64) ([]*MusicSong, error) {
	var items []*MusicSong
	err := r.selectSongs(ctx).
		Joins("JOIN music_album_song ON music_album_song.song_id = music_song.id").
		Where("music_album_song.album_id = ?", albumID).
		Order("music_album_song.position ASC").
		Find(&items).Error
	return items, err
}

func (r *repository) ListAlbumRefsBySongIDs(ctx context.Context, songIDs []int64) (map[int64][]AlbumRefRow, error) {
	out := map[int64][]AlbumRefRow{}
	if len(songIDs) == 0 {
		return out, nil
	}
	var rows []AlbumRefRow
	err := r.db.WithContext(ctx).
		Table("music_album_song").
		Select("music_album_song.song_id, music_album_song.album_id, music_album_song.position, music_album.title, music_album.cover_path, music_album.release_date, music_album.date_precision").
		Joins("JOIN music_album ON music_album.id = music_album_song.album_id").
		Where("music_album_song.song_id IN ?", songIDs).
		Order("music_album_song.album_id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.SongID] = append(out[row.SongID], row)
	}
	return out, nil
}

// ============ 内部 ============

func (r *repository) albumPage(base *gorm.DB, offset, limit int, order string) ([]*MusicAlbum, int64, error) {
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*MusicAlbum
	err := base.Session(&gorm.Session{}).Order(order).Offset(offset).Limit(limit).Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *repository) songPage(base *gorm.DB, offset, limit int, order string) ([]*MusicSong, int64, error) {
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*MusicSong
	err := base.Session(&gorm.Session{}).
		Order(order).Offset(offset).Limit(limit).Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// artistOrder 歌手目录的排序 —— 专辑数倒序, 同数按 id 升序 (⭐ 全序: 同数的歌手顺序固定)。
const artistOrder = "album_count DESC, music_artist.id ASC"

// ListArtists 按主歌手聚合专辑数, 同一次聚合带出发行年份的最早 / 最晚与地区。
//
// ⭐ JOIN (而不是 LEFT JOIN) 是刻意的: 没有主歌手专辑的歌手 (只在合唱署名里出现) 不进目录 ——
//
//	点进去是空页, 等于给了一个点不动的入口。
//
// ⭐ 年份与专辑数是同一组行 (他作为主歌手的专辑) 上的聚合, 口径天然一致;
// 发行日为 NULL 的专辑不参与 MIN / MAX, 全部为 NULL 时 COALESCE 成 0 (= 不知道)。
func (r *repository) ListArtists(ctx context.Context, name string, limit int) ([]ArtistRow, error) {
	var rows []ArtistRow
	q := r.db.WithContext(ctx).
		Table("music_artist").
		Select("music_artist.id AS id, music_artist.name AS name, COUNT(music_album.id) AS album_count, " +
			"COALESCE(MIN(YEAR(music_album.release_date)), 0) AS first_year, " +
			"COALESCE(MAX(YEAR(music_album.release_date)), 0) AS last_year, " +
			"COALESCE(music_artist.country, '') AS country").
		Joins("JOIN music_album ON music_album.primary_artist_id = music_artist.id")
	if name != "" {
		q = q.Where("music_artist.name = ?", name)
	}
	err := q.Group("music_artist.id, music_artist.name, music_artist.country").
		Order(artistOrder).
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// LatestCoverPaths 每位歌手最新一张带封面的专辑的封面路径。
//
// ⚠️ 刻意拆成"一次取回、在 Go 里挑第一张", ⛔ 不写关联子查询
//
//	(SELECT ... WHERE a.primary_artist_id = music_artist.id ORDER BY ... LIMIT 1):
//	生产是 TiDB, 它对关联子查询的求值与 MySQL 不同 (2026-09-13 升级时踩过"提前求值"),
//	同一条 SQL 在 dev (MySQL) 对、在 prod 错, 且不报错。
//	这里的数据量是"几个歌手 × 几十张专辑", 取回来挑一遍比任何子查询都稳。
func (r *repository) LatestCoverPaths(ctx context.Context, artistIDs []int64) (map[int64]string, error) {
	if len(artistIDs) == 0 {
		return map[int64]string{}, nil
	}
	var rows []coverRow
	err := r.db.WithContext(ctx).
		Table("music_album").
		Select("primary_artist_id, cover_path").
		Where("primary_artist_id IN ? AND cover_path IS NOT NULL AND cover_path <> ''", artistIDs).
		// ⚠️ 发行日未知 (NULL) 的排在最后 —— DESC 下 MySQL/TiDB 都把 NULL 放末尾
		Order("primary_artist_id, release_date DESC, id DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return firstCoverPerArtist(rows), nil
}

// SongCountsByArtist 见接口注释。
//
// ⭐ 按 music_song.primary_artist_id 计数 —— 与 ListSongsByArtist (JOIN 主歌手后按名字筛) 是同一组行:
// music_song 一首歌一行, 所以也是按歌去重的数。⛔ 不 JOIN music_album_song (那会把收在两张专辑里的歌数两次)。
// 单独一条 GROUP BY 而不并进 ListArtists: 并进去要同时 JOIN 专辑与歌曲, 两边的行会互相乘。
func (r *repository) SongCountsByArtist(ctx context.Context, artistIDs []int64) (map[int64]int, error) {
	out := map[int64]int{}
	if len(artistIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ArtistID int64 `gorm:"column:primary_artist_id"`
		N        int   `gorm:"column:n"`
	}
	err := r.db.WithContext(ctx).
		Table("music_song").
		Select("primary_artist_id, COUNT(*) AS n").
		Where("primary_artist_id IN ?", artistIDs).
		Group("primary_artist_id").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ArtistID] = row.N
	}
	return out, nil
}

// coverRow 是 LatestCoverPaths 查询的一行。
type coverRow struct {
	PrimaryArtistID int64  `gorm:"column:primary_artist_id"`
	CoverPath       string `gorm:"column:cover_path"`
}

// firstCoverPerArtist 从【已按 (歌手, 发行日 DESC, id DESC) 排好】的行里, 取每位歌手的第一行。
// ⚠️ 正确性依赖输入顺序 —— 查询的 ORDER BY 与这里是一对, ⛔ 改一边必须看另一边。
func firstCoverPerArtist(rows []coverRow) map[int64]string {
	out := make(map[int64]string)
	for _, row := range rows {
		if _, seen := out[row.PrimaryArtistID]; !seen {
			out[row.PrimaryArtistID] = row.CoverPath
		}
	}
	return out
}
