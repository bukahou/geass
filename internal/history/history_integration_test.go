package history

import (
	"context"
	"os"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 换集、按集查进度、列表按作品折叠, 都是 SQL 的行为 —— 内存假实现验不到 WHERE 写错这一类。
//
// 无 GEASS_TEST_DB_DSN 时跳过。DSN 指向的库里要有 history 表 (结构同线上)。
// 每个测试用一个新生成的 user_id, 结束时只删这个 user_id 的行 (history 与 watch_log), 不碰库里其它数据。
const historyTestDSNEnv = "GEASS_TEST_DB_DSN"

func openHistoryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv(historyTestDSNEnv)
	if dsn == "" {
		t.Skipf("未设置 %s, 跳过落库测试", historyTestDSNEnv)
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger:         logger.Default.LogMode(logger.Silent),
		TranslateError: true,
	})
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	if !db.Migrator().HasTable(&History{}) {
		t.Fatalf("测试库里没有 history 表")
	}
	return db
}

// newHistoryTestUser 生成一个新用户 id, 并在测试结束时删掉它的全部历史行。
func newHistoryTestUser(t *testing.T, db *gorm.DB) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, model := range []any{&History{}, &WatchLog{}} {
			if err := db.Where("user_id = ?", id).Delete(model).Error; err != nil {
				t.Errorf("清理测试行失败: %v", err)
			}
		}
	})
	return id
}

// emptyMediaClient 不提供任何作品信息 —— 这组测试只关心历史行本身。
type emptyMediaClient struct{}

func (emptyMediaClient) BatchGetByType(context.Context, string, []int64) (map[int64]*client.MediaInfo, error) {
	return map[int64]*client.MediaInfo{}, nil
}

func historyRowsOf(t *testing.T, db *gorm.DB, userID binuuid.ID, mediaType string, mediaID int64) map[int32]History {
	t.Helper()
	var rows []History
	if err := db.Where("user_id = ? AND media_type = ? AND media_id = ?", userID, mediaType, mediaID).
		Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make(map[int32]History, len(rows))
	for _, r := range rows {
		if _, dup := out[r.Episode]; dup {
			t.Fatalf("第 %d 集出现了两行", r.Episode)
		}
		out[r.Episode] = r
	}
	return out
}

func Test落库_换集后每一集的进度各自保存(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	const animeID = 990001

	steps := []func() error{
		func() error { return svc.RecordPlay(ctx, user, MediaTypeAnime, animeID, 1) },
		func() error {
			_, err := svc.UpdateProgress(ctx, user, MediaTypeAnime, animeID, 1, 600, 1440)
			return err
		},
		func() error { return svc.RecordPlay(ctx, user, MediaTypeAnime, animeID, 2) },
		func() error {
			_, err := svc.UpdateProgress(ctx, user, MediaTypeAnime, animeID, 2, 30, 1440)
			return err
		},
	}
	for i, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("第 %d 步: %v", i+1, err)
		}
	}

	rows := historyRowsOf(t, db, user, MediaTypeAnime, animeID)
	if len(rows) != 2 {
		t.Fatalf("看了第 1、2 集应有 2 行, 实际 %d 行: %+v", len(rows), rows)
	}
	if got := rows[1].WatchDuration; got != 600 {
		t.Errorf("第 1 集进度应保持 600 秒, 实际 %d", got)
	}
	if got := rows[2].WatchDuration; got != 30 {
		t.Errorf("第 2 集进度应为 30 秒, 实际 %d", got)
	}

	// 作品级进度 = 最近播放的那一集
	latest, err := svc.GetProgress(ctx, user, MediaTypeAnime, animeID)
	if err != nil || latest == nil {
		t.Fatalf("GetProgress: view=%v err=%v", latest, err)
	}
	if latest.Episode != 2 || latest.WatchDuration != 30 {
		t.Errorf("作品级进度应是第 2 集 30 秒, 实际第 %d 集 %d 秒", latest.Episode, latest.WatchDuration)
	}

	// 前面的集仍能按集查到
	ep1, err := svc.GetAnimeEpisodeProgress(ctx, user, animeID, 1)
	if err != nil || ep1 == nil {
		t.Fatalf("按集查第 1 集: view=%v err=%v", ep1, err)
	}
	if ep1.WatchDuration != 600 {
		t.Errorf("第 1 集按集查应为 600 秒, 实际 %d", ep1.WatchDuration)
	}
}

func Test落库_开始播放只刷新这一集的播放时间(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	const dramaID = 990002

	if _, err := svc.UpdateProgress(ctx, user, MediaTypeDrama, dramaID, 1, 100, 2400); err != nil {
		t.Fatal(err)
	}
	// 把第 1 集的播放时间拨回过去, 之后看它有没有被别的集牵动
	if err := db.Model(&History{}).Where("user_id = ? AND episode = 1", user).
		Update("played_at", gorm.Expr("played_at - INTERVAL 1 DAY")).Error; err != nil {
		t.Fatal(err)
	}
	before := historyRowsOf(t, db, user, MediaTypeDrama, dramaID)[1].PlayedAt

	if err := svc.RecordPlay(ctx, user, MediaTypeDrama, dramaID, 3); err != nil {
		t.Fatal(err)
	}
	rows := historyRowsOf(t, db, user, MediaTypeDrama, dramaID)
	if _, ok := rows[3]; !ok {
		t.Fatalf("开始播放第 3 集应新建这一集的行, 实际 %+v", rows)
	}
	if !rows[1].PlayedAt.Equal(before) {
		t.Errorf("开始播放第 3 集不该改第 1 集的播放时间: %v → %v", before, rows[1].PlayedAt)
	}
}

func Test落库_历史列表每部作品只出现一次(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	const animeID, dramaID = 990003, 990004

	report := func(mt string, id int64, ep, sec int32) {
		t.Helper()
		if _, err := svc.UpdateProgress(ctx, user, mt, id, ep, sec, 1440); err != nil {
			t.Fatal(err)
		}
	}
	report(MediaTypeAnime, animeID, 1, 1400)
	report(MediaTypeAnime, animeID, 2, 1400)
	report(MediaTypeAnime, animeID, 3, 50)
	report(MediaTypeDrama, dramaID, 1, 10)
	// 让 drama 明确早于 anime 的最后一集
	if err := db.Model(&History{}).Where("user_id = ? AND media_type = ?", user, MediaTypeDrama).
		Update("played_at", gorm.Expr("played_at - INTERVAL 1 HOUR")).Error; err != nil {
		t.Fatal(err)
	}

	page, err := svc.List(ctx, user, ListFilter{}, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("两部作品应列 2 条 (total=2), 实际 total=%d items=%d", page.Total, len(page.Items))
	}
	first := page.Items[0]
	if first.MediaType != MediaTypeAnime || first.Episode != 3 || first.WatchDuration != 50 {
		t.Errorf("第一条应是 anime 最近看的第 3 集 50 秒, 实际 %s 第 %d 集 %d 秒",
			first.MediaType, first.Episode, first.WatchDuration)
	}

	// 按类型过滤时同样折叠
	animeOnly, err := svc.List(ctx, user, ListFilter{MediaTypes: []string{MediaTypeAnime}}, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if animeOnly.Total != 1 || len(animeOnly.Items) != 1 {
		t.Errorf("只看 anime 应 1 条, 实际 total=%d items=%d", animeOnly.Total, len(animeOnly.Items))
	}

	// 翻页按作品计: 每页 1 条时第 2 页是 drama
	second, err := svc.List(ctx, user, ListFilter{}, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || second.Items[0].MediaType != MediaTypeDrama {
		t.Errorf("每页 1 条时第 2 页应是 drama, 实际 %+v", second.Items)
	}
}

func Test落库_换集后观看时长按这一集的位置算(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, NewWatchLogStore(db))
	const animeID = 990005

	if _, err := svc.UpdateProgress(ctx, user, MediaTypeAnime, animeID, 1, 1200, 1440); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordPlay(ctx, user, MediaTypeAnime, animeID, 2); err != nil {
		t.Fatal(err)
	}
	// 第 2 集开始播放是 20 秒前
	if err := db.Model(&History{}).Where("user_id = ? AND episode = 2", user).
		Update("played_at", gorm.Expr("played_at - INTERVAL 20 SECOND")).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProgress(ctx, user, MediaTypeAnime, animeID, 2, 15, 1440); err != nil {
		t.Fatal(err)
	}

	var logs []WatchLog
	if err := db.Where("user_id = ? AND episode = 2", user).Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Seconds != 15 {
		t.Fatalf("第 2 集看了 15 秒应记一段 15 秒, 实际 %+v (拿第 1 集的 1200 秒去减就会是负数而丢掉)", logs)
	}
}

func Test落库_只要没看完的按每部作品最近那一集判(t *testing.T) {
	db := openHistoryTestDB(t)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	const animeA, animeB, dramaC = 990011, 990012, 990013

	report := func(mt string, id int64, ep, sec int32) {
		t.Helper()
		if _, err := svc.UpdateProgress(ctx, user, mt, id, ep, sec, 1440); err != nil {
			t.Fatal(err)
		}
	}
	report(MediaTypeAnime, animeA, 1, 1400) // A: 第 1 集看完
	report(MediaTypeAnime, animeA, 2, 100)  //    最近的第 2 集没看完 → 留
	report(MediaTypeAnime, animeB, 1, 100)  // B: 第 1 集没看完
	report(MediaTypeAnime, animeB, 2, 1400) //    最近的第 2 集看完 → 整部不出现, 不退回第 1 集
	report(MediaTypeDrama, dramaC, 1, 100)  // C: 没看完 → 留
	// 让写入顺序成为播放先后 (同一秒内的写入靠 id 排, 这里显式拉开)
	for i, w := range []struct {
		id int64
		ep int32
	}{{animeA, 1}, {animeB, 1}, {animeA, 2}, {animeB, 2}} {
		if err := db.Model(&History{}).Where("user_id = ? AND media_id = ? AND episode = ?", user, w.id, w.ep).
			Update("played_at", gorm.Expr("played_at - INTERVAL ? MINUTE", 10-i)).Error; err != nil {
			t.Fatal(err)
		}
	}

	all, err := svc.List(ctx, user, ListFilter{}, 1, 20)
	if err != nil || all.Total != 3 {
		t.Fatalf("对照: 不过滤时应 3 部, 实际 total=%v err=%v", all.Total, err)
	}

	unfinished, err := svc.List(ctx, user, ListFilter{UnfinishedOnly: true}, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]int32{}
	for _, it := range unfinished.Items {
		got[it.MediaID] = it.Episode
	}
	if unfinished.Total != 2 || len(got) != 2 || got[animeA] != 2 || got[dramaC] != 1 {
		t.Fatalf("没看完的应是 A 第 2 集与 C (total=2), 实际 total=%d %v", unfinished.Total, got)
	}

	animeOnly, err := svc.List(ctx, user, ListFilter{MediaTypes: []string{MediaTypeAnime}, UnfinishedOnly: true}, 1, 20)
	if err != nil || animeOnly.Total != 1 || animeOnly.Items[0].MediaID != animeA {
		t.Fatalf("anime 里没看完的只有 A, 实际 %+v err=%v", animeOnly, err)
	}
}
