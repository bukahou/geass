package music

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
)

// fakeArtistRepo 只实现歌手目录用到的两个方法。
// ⚠️ 嵌入接口占位其余方法: 测试若意外调到别的方法会 nil panic, ⛔ 不会静默通过。
type fakeArtistRepo struct {
	Repository
	rows     []ArtistRow
	covers   map[int64]string
	gotLimit int
	gotIDs   []int64
}

func (f *fakeArtistRepo) ListArtists(_ context.Context, limit int) ([]ArtistRow, error) {
	f.gotLimit = limit
	return f.rows, nil
}

func (f *fakeArtistRepo) LatestCoverPaths(_ context.Context, ids []int64) (map[int64]string, error) {
	f.gotIDs = ids
	return f.covers, nil
}

// ⭐ 封面拼成完整 URL; 没有封面的歌手给空串 —— ⛔ 不能是 "https://cdn/" 这种拼坏的地址,
// 客户端据空串画占位, 拿到坏地址只会显示一张裂图。
func Test歌手目录_封面拼URL且无封面为空串(t *testing.T) {
	repo := &fakeArtistRepo{
		rows:   []ArtistRow{{ID: 1, Name: "许嵩", AlbumCount: 23}, {ID: 9, Name: "黄龄", AlbumCount: 2}},
		covers: map[int64]string{1: "music/xs/cover.jpg"}, // 黄龄没有封面
	}
	svc := NewService(repo, shared.NewURLBuilder("https://cdn.example.com"))
	got, err := svc.ListArtists(context.Background(), 0)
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
		_, _ = NewService(repo, shared.NewURLBuilder("https://cdn")).ListArtists(context.Background(), in)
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
	if _, err := repo.ListArtists(context.Background(), 50); err != nil {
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
