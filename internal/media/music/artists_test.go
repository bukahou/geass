package music

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// fakeArtistRepo 只实现歌手目录用到的两个方法。
// ⚠️ 嵌入接口占位其余方法: 测试若意外调到别的方法会 nil panic, ⛔ 不会静默通过。
type fakeArtistRepo struct {
	Repository
	rows       []ArtistRow
	covers     map[int64]string
	songs      map[int64]int
	gotLimit   int
	gotIDs     []int64
	gotSongIDs []int64
}

func (f *fakeArtistRepo) ListArtists(_ context.Context, _ string, limit int) ([]ArtistRow, error) {
	f.gotLimit = limit
	return f.rows, nil
}

func (f *fakeArtistRepo) LatestCoverPaths(_ context.Context, ids []int64) (map[int64]string, error) {
	f.gotIDs = ids
	return f.covers, nil
}

func (f *fakeArtistRepo) SongCountsByArtist(_ context.Context, ids []int64) (map[int64]int, error) {
	f.gotSongIDs = ids
	return f.songs, nil
}

// ⭐ 封面拼成完整 URL; 没有封面的歌手给空串 —— ⛔ 不能是 "https://cdn/" 这种拼坏的地址,
// 客户端据空串画占位, 拿到坏地址只会显示一张裂图。
func Test歌手目录_封面拼URL且无封面为空串(t *testing.T) {
	repo := &fakeArtistRepo{
		rows:   []ArtistRow{{ID: 1, Name: "许嵩", AlbumCount: 23}, {ID: 9, Name: "黄龄", AlbumCount: 2}},
		covers: map[int64]string{1: "music/xs/cover.jpg"}, // 黄龄没有封面
	}
	svc := NewService(repo, shared.NewURLBuilder("https://cdn.example.com"))
	got, err := svc.ListArtists(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if len(got) != 2 || got[0].Name != "许嵩" || got[0].AlbumCount != 23 {
		t.Fatalf("顺序与计数应原样保留 (排序是仓储定的), 实际 %+v", got)
	}
	if !strings.HasPrefix(got[0].CoverURL, "https://cdn.example.com/") || !strings.HasSuffix(got[0].CoverURL, "cover.jpg") {
		t.Fatalf("封面应拼成完整 URL, 实际 %q", got[0].CoverURL)
	}
	if got[1].CoverURL != "" {
		t.Fatalf("没有封面的歌手应为空串, 实际 %q", got[1].CoverURL)
	}
	// 封面是【按这批歌手的 id】一次取的, ⛔ 不是逐个查
	if len(repo.gotIDs) != 2 || repo.gotIDs[0] != 1 || repo.gotIDs[1] != 9 {
		t.Fatalf("应一次取这批歌手的封面, 实际 ids=%v", repo.gotIDs)
	}
}

func Test歌手目录_limit归一化(t *testing.T) {
	for in, want := range map[int]int{0: 50, -3: 50, 7: 7, 200: 200, 9999: 200} {
		repo := &fakeArtistRepo{}
		_, _ = NewService(repo, shared.NewURLBuilder("https://cdn")).ListArtists(context.Background(), "", in)
		if repo.gotLimit != want {
			t.Errorf("limit=%d 应归一成 %d, 实际 %d", in, want, repo.gotLimit)
		}
	}
}

// ⭐ 每位歌手取【第一行】= 最新的一张 (输入已按 歌手, 发行日 DESC 排好)。
func Test歌手目录_每位歌手取最新一张封面(t *testing.T) {
	got := firstCoverPerArtist([]coverRow{
		{PrimaryArtistID: 1, CoverPath: "newest.jpg"},
		{PrimaryArtistID: 1, CoverPath: "older.jpg"},
		{PrimaryArtistID: 9, CoverPath: "only.jpg"},
	})
	if got[1] != "newest.jpg" || got[9] != "only.jpg" || len(got) != 2 {
		t.Fatalf("应取每位歌手的第一行, 实际 %v", got)
	}
}

func dryRunMusicDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(
		mysql.New(mysql.Config{DSN: "dry:run@tcp(127.0.0.1:3306)/x", SkipInitializeWithVersion: true}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true},
	)
	if err != nil {
		t.Fatalf("构造 DryRun DB 失败: %v", err)
	}
	return db
}

// ⚠️ 口径钉在 SQL 形状上 (DryRun, 不连库):
//   - 必须是 INNER JOIN: LEFT JOIN 会把"只在合唱署名里出现"的歌手以 0 张带进目录, 点进去是空页
//   - 必须按主歌手关联: 与 by-facet(artist) 同一口径, 目录的数字与点进去看到的一致
//   - 排序必须是全序: 同专辑数的歌手顺序固定
func Test歌手目录_SQL口径(t *testing.T) {
	var sql string
	db := dryRunMusicDB(t)
	_ = db.Callback().Query().After("gorm:query").Register("capture", func(tx *gorm.DB) { sql = tx.Statement.SQL.String() })
	repo := &repository{db: db}
	if _, err := repo.ListArtists(context.Background(), "", 50); err != nil {
		t.Fatalf("DryRun 不该出错: %v", err)
	}
	if sql == "" {
		t.Fatal("没有生成 SQL, DryRun 没生效 —— 下面的断言全都不算数")
	}
	up := strings.ToUpper(sql)
	if strings.Contains(up, "LEFT JOIN") || !strings.Contains(up, "JOIN MUSIC_ALBUM ON MUSIC_ALBUM.PRIMARY_ARTIST_ID = MUSIC_ARTIST.ID") {
		t.Fatalf("必须按主歌手 INNER JOIN, 实际: %s", sql)
	}
	if !strings.Contains(sql, "ORDER BY album_count DESC, music_artist.id ASC") {
		t.Fatalf("排序必须是 (专辑数 DESC, id ASC) 的全序, 实际: %s", sql)
	}
}

// 只要一位: 按本名精确匹配 (与 ListAlbumsByArtist 同一列), 不给名字时不加条件。
func Test歌手目录_只要一位(t *testing.T) {
	var sql string
	db := dryRunMusicDB(t)
	_ = db.Callback().Query().After("gorm:query").Register("capture", func(tx *gorm.DB) { sql = tx.Statement.SQL.String() })
	repo := &repository{db: db}
	for name, want := range map[string]bool{"许嵩": true, "": false} {
		if _, err := repo.ListArtists(context.Background(), name, 50); err != nil {
			t.Fatalf("DryRun 不该出错: %v", err)
		}
		if !strings.Contains(sql, "music_album.primary_artist_id") {
			t.Fatalf("没有抓到目录的 SQL: %s", sql)
		}
		if got := strings.Contains(sql, "WHERE music_artist.name = "); got != want {
			t.Errorf("名字 %q: 有没有按名字筛应为 %v, 实际 SQL: %s", name, want, sql)
		}
	}
}

// 专辑总时长: 有一首不知道就不给 (⛔ 不按 0 加)。
func Test专辑总时长(t *testing.T) {
	songs := func(seconds ...int32) []*SongView {
		out := make([]*SongView, 0, len(seconds))
		for _, d := range seconds {
			out = append(out, &SongView{MusicSong: &MusicSong{Duration: d}})
		}
		return out
	}
	if v := totalDurationOf(songs(240, 200)); v == nil || *v != 440 {
		t.Errorf("应为 440, 实际 %v", v)
	}
	if v := totalDurationOf(songs(240, 0)); v != nil {
		t.Errorf("有一首的时长未知, 不该给, 实际 %d", *v)
	}
	if v := totalDurationOf(nil); v != nil {
		t.Errorf("没有曲目, 不该给, 实际 %d", *v)
	}
}

// ⭐ 歌曲数、年份、地区原样带出; 歌曲数也是【按这批歌手的 id】一次取的。
// 没有歌曲的歌手 (map 里没有他) 是 0, 由网关省略 —— ⛔ 不能因为查不到就丢掉这位歌手。
func Test歌手目录_歌曲数年份地区(t *testing.T) {
	repo := &fakeArtistRepo{
		rows: []ArtistRow{
			{ID: 1, Name: "许嵩", AlbumCount: 23, FirstYear: 2006, LastYear: 2024, Country: "CN"},
			{ID: 9, Name: "黄龄", AlbumCount: 2},
		},
		songs: map[int64]int{1: 180},
	}
	got, err := NewService(repo, shared.NewURLBuilder("https://cdn")).ListArtists(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	if got[0].SongCount != 180 || got[0].FirstYear != 2006 || got[0].LastYear != 2024 || got[0].Country != "CN" {
		t.Fatalf("许嵩的歌曲数 / 年份 / 地区应原样带出, 实际 %+v", got[0])
	}
	if got[1].SongCount != 0 || got[1].FirstYear != 0 || got[1].Country != "" {
		t.Fatalf("黄龄没有这些信息时应为零值, 实际 %+v", got[1])
	}
	if len(repo.gotSongIDs) != 2 || repo.gotSongIDs[0] != 1 || repo.gotSongIDs[1] != 9 {
		t.Fatalf("歌曲数应按这批歌手的 id 一次取, 实际 ids=%v", repo.gotSongIDs)
	}
}

// captureSQL 用 DryRun 跑一次查询, 返回生成的 SQL (不连库)。
func captureSQL(t *testing.T, run func(r *repository) error) string {
	t.Helper()
	var sql string
	db := dryRunMusicDB(t)
	// Explain 把绑定参数代回 SQL, 断言才能看到 'album' 这样的取值。
	_ = db.Callback().Query().After("gorm:query").Register("capture", func(tx *gorm.DB) {
		sql = tx.Dialector.Explain(tx.Statement.SQL.String(), tx.Statement.Vars...)
	})
	if err := run(&repository{db: db}); err != nil {
		t.Fatalf("DryRun 不该出错: %v", err)
	}
	if sql == "" {
		t.Fatal("没有生成 SQL, DryRun 没生效 —— 下面的断言全都不算数")
	}
	return sql
}

// ⚠️ 年份与专辑数必须是【同一组行】(他作为主歌手的专辑) 上的聚合, 且 NULL 发行日不让整行变 NULL。
func Test歌手目录_年份与地区在同一次聚合里(t *testing.T) {
	sql := captureSQL(t, func(r *repository) error { _, err := r.ListArtists(context.Background(), "", 50); return err })
	for _, want := range []string{
		"COALESCE(MIN(YEAR(music_album.release_date)), 0) AS first_year",
		"COALESCE(MAX(YEAR(music_album.release_date)), 0) AS last_year",
		"COALESCE(music_artist.country, '') AS country",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("应含 %q, 实际: %s", want, sql)
		}
	}
}

// ⭐ 歌曲数按 music_song 的主歌手计 —— 与 ListSongsByArtist 同一组行, 天然按歌去重。
// ⛔ 不能 JOIN music_album_song: 收在两张专辑里的歌会被数两次。
func Test歌手目录_歌曲数按主歌手且不连专辑关联表(t *testing.T) {
	sql := captureSQL(t, func(r *repository) error {
		_, err := r.SongCountsByArtist(context.Background(), []int64{1, 9})
		return err
	})
	if !strings.Contains(sql, "FROM `music_song`") || !strings.Contains(sql, "primary_artist_id IN") {
		t.Fatalf("应按 music_song.primary_artist_id 计数, 实际: %s", sql)
	}
	if strings.Contains(sql, "music_album_song") {
		t.Fatalf("不该连 music_album_song (会重复计数), 实际: %s", sql)
	}
}

// ⭐ 分组在 SQL 里: albums = album_type 'album', singles = 其余; 不分组时不加条件。
// 阴性对照: 不分组的 SQL 里不能出现 album_type —— 否则「缺省 = 与加字段之前完全相同」不成立。
func Test专辑分组_条件在SQL里(t *testing.T) {
	byArtist := func(g AlbumGroup) string {
		return captureSQL(t, func(r *repository) error {
			_, _, err := r.ListAlbumsByArtist(context.Background(), "许嵩", g, 0, 20)
			return err
		})
	}
	if got := byArtist(AlbumGroupAlbums); !strings.Contains(got, "music_album.album_type = 'album'") {
		t.Fatalf("albums 应限定 album_type = 'album', 实际: %s", got)
	}
	if got := byArtist(AlbumGroupSingles); !strings.Contains(got, "music_album.album_type <> 'album'") {
		t.Fatalf("singles 应限定 album_type <> 'album', 实际: %s", got)
	}
	if got := byArtist(AlbumGroupAll); strings.Contains(got, "album_type") {
		t.Fatalf("不分组时不该有 album_type 条件, 实际: %s", got)
	}
	order := captureSQL(t, func(r *repository) error {
		_, _, err := r.ListAlbumsByOrder(context.Background(), AlbumGroupSingles, 0, 20)
		return err
	})
	if !strings.Contains(order, "music_album.album_type <> 'album'") {
		t.Fatalf("按发行日的全量列表也应支持分组, 实际: %s", order)
	}
}

// 认不出的分组报错, ⛔ 不当成「不分组」(那样调用方拿到全部专辑还以为是筛过的)。
func Test专辑分组_认不出的值报错(t *testing.T) {
	if _, err := albumGroupFromProto(musicv1.AlbumGroup(99)); err == nil {
		t.Fatal("未知分组应报错")
	}
	if g, err := albumGroupFromProto(musicv1.AlbumGroup_ALBUM_GROUP_UNSPECIFIED); err != nil || g != AlbumGroupAll {
		t.Fatalf("缺省应为不分组, 实际 %v %v", g, err)
	}
}
