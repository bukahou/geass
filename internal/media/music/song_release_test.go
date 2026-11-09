package music

import (
	"context"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func day(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

// ⭐ 歌曲的发行日 = 出处专辑里【最早】那张 (首次发行), 精度跟着那一张走。
// ⛔ 不是 albums[0] —— albums 按 album_id 升序, id 小不代表发行早。
func Test歌曲发行日_取最早一张专辑并带它的精度(t *testing.T) {
	d, p := earliestRelease([]AlbumRefRow{
		{AlbumID: 11, ReleaseDate: day(2009, 3, 1), DatePrecision: "day"},
		{AlbumID: 12, ReleaseDate: day(2006, 1, 1), DatePrecision: "year"},
		{AlbumID: 13}, // 没有日期的专辑不参与
	})
	if d == nil || !d.Equal(*day(2006, 1, 1)) || p != "year" {
		t.Fatalf("应取 2006 那张且精度为 year, 实际 %v %q", d, p)
	}
	if d, p := earliestRelease([]AlbumRefRow{{AlbumID: 1}}); d != nil || p != "" {
		t.Fatalf("全都没有日期时应返回 (nil, \"\"), 实际 %v %q", d, p)
	}
}

// ⭐ 卡片 / proto 上的日期与列表的排序键必须同一口径 (都是最早那张), 且 nil 给空串。
func Test歌曲映射_发行日原样给且无日期为空串(t *testing.T) {
	s := songToProto(&SongView{MusicSong: &MusicSong{ID: 1}, ReleaseDate: day(2006, 1, 1), DatePrecision: "year"})
	if s.GetReleaseDate() != "2006-01-01" || s.GetDatePrecision() != "year" {
		t.Fatalf("应原样给日期与精度 (截断是网关的事), 实际 %q %q", s.GetReleaseDate(), s.GetDatePrecision())
	}
	if s := songToProto(&SongView{MusicSong: &MusicSong{ID: 2}}); s.GetReleaseDate() != "" {
		t.Fatalf("没有日期时应为空串, 实际 %q", s.GetReleaseDate())
	}
}

// ⚠️ 口径钉在 SQL 形状上 (DryRun, 不连库):
//   - 必须 LEFT JOIN 按 song_id 分组的派生表: 每首歌只连出一行 (收在两张专辑里的不重复),
//     且不在任何专辑里的歌不被丢掉 (INNER JOIN 会丢)
//   - 排序键是 MIN(release_date), 与 earliestRelease 同一口径
//   - 第二键 music_song.id DESC 不可省: 同一张专辑的歌发行日全相同
func Test歌曲按发行日_SQL口径(t *testing.T) {
	var sqls []string
	db := dryRunMusicDB(t)
	_ = db.Callback().Query().After("gorm:query").Register("capture", func(tx *gorm.DB) { sqls = append(sqls, tx.Statement.SQL.String()) })
	repo := &repository{db: db}
	if _, _, err := repo.ListSongsByRelease(context.Background(), 40, 20); err != nil {
		t.Fatalf("DryRun 不该出错: %v", err)
	}
	if len(sqls) == 0 {
		t.Fatal("没有生成 SQL, DryRun 没生效 —— 下面的断言全都不算数")
	}
	sql := sqls[len(sqls)-1]
	for _, want := range []string{
		"LEFT JOIN (SELECT music_album_song.song_id, MIN(music_album.release_date) AS song_release",
		"GROUP BY `music_album_song`.`song_id`",
		"ORDER BY sr.song_release DESC, music_song.id DESC",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("SQL 缺少 %q\n实际: %s", want, sql)
		}
	}
	if strings.Contains(sql, "lyrics,") {
		t.Fatalf("列表不该取歌词列, 实际: %s", sql)
	}
}
