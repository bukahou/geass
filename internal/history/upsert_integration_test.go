package history

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 新增撞上已有的那一集时变成更新 (唯一键 uk_history_user_media_episode), 以及没有这个键时与普通新增一样。

func progressRow(user binuuid.ID, mediaID int64, episode, watched, total int32) *History {
	percent := float64(watched) / float64(total) * 100
	return &History{
		UserID: user, MediaType: mediatype.Anime, MediaID: mediaID, Episode: episode,
		WatchDuration: watched, TotalDuration: total,
		ProgressPercent: percent, IsCompleted: percent >= IsCompletedThreshold,
	}
}

// setPlayedAt 把这一集的播放时间拨回过去, 好看出写入有没有刷新它。
func setPlayedAt(t *testing.T, db *gorm.DB, user binuuid.ID, mediaID int64, at time.Time) {
	t.Helper()
	err := db.Model(&History{}).Where("user_id = ? AND media_id = ?", user, mediaID).Update("played_at", at).Error
	if err != nil {
		t.Fatal(err)
	}
}

// 百分比那一列只放得下 999.99: 报上来的位置远远越过时长时 (时长报小了), 按放得下的最大值记, 不让整次上报失败。
func Test落库_位置远超时长也存得下(t *testing.T) {
	db := openHistoryTestDB(t)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	for i, r := range []struct {
		watched, total int32
		want           float64
	}{{990, 100, 990}, {1000, 100, 999.99}, {86400, 1, 999.99}} {
		for _, when := range []string{"新的一集", "再报一次"} {
			got, err := svc.UpdateProgress(ctx, user, mediatype.Movie, 990201+int64(i), 1, r.watched, r.total)
			if err != nil {
				t.Fatalf("%d/%d %s: %v", r.watched, r.total, when, err)
			}
			if got.ProgressPercent != r.want || !got.IsCompleted {
				t.Errorf("%d/%d %s: 百分比 %v 看完 %v, 应为 %v / true", r.watched, r.total, when, got.ProgressPercent, got.IsCompleted, r.want)
			}
		}
	}
}

// ⭐ 撞键更新与按主键更新的结果逐列一致: 走哪条路, 这一集最后都是同一个样子。
// 包括「已看完的重新从头看」: 完成标记跟着这次的进度变回没看完 (按主键更新本来就是这样)。
func Test落库_撞键更新与按主键更新逐列一致(t *testing.T) {
	db := openHistoryTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	past := time.Now().Add(-48 * time.Hour).Truncate(time.Second)

	reports := []struct {
		name           string
		watched, total int32
	}{
		{"看到一半", 700, 1400},
		{"看完", 1390, 1400},
		{"看完后重新从头看", 30, 1400},
		{"时长变了", 45, 1500},
	}
	const byID, byKey = 990101, 990102 // 两部作品: 一部一直按主键更新, 一部一直撞键更新
	user := newHistoryTestUser(t, db)
	for _, id := range []int64{byID, byKey} {
		if err := repo.InsertProgress(ctx, progressRow(user, id, 1, 100, 1400)); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range reports {
		setPlayedAt(t, db, user, byID, past)
		setPlayedAt(t, db, user, byKey, past)
		h := progressRow(user, byKey, 1, r.watched, r.total)
		existing := historyRowsOf(t, db, user, mediatype.Anime, byID)[1]
		if err := repo.UpdateProgressByID(ctx, existing.ID, r.watched, r.total, h.ProgressPercent, h.IsCompleted); err != nil {
			t.Fatal(err)
		}
		if err := repo.InsertProgress(ctx, h); err != nil {
			t.Fatal(err)
		}
		a, b := historyRowsOf(t, db, user, mediatype.Anime, byID)[1], historyRowsOf(t, db, user, mediatype.Anime, byKey)[1]
		if a.WatchDuration != b.WatchDuration || a.TotalDuration != b.TotalDuration ||
			a.ProgressPercent != b.ProgressPercent || a.IsCompleted != b.IsCompleted {
			t.Errorf("%s: 按主键更新 %+v, 撞键更新 %+v", r.name, a, b)
		}
		if b.WatchDuration != r.watched || b.IsCompleted != h.IsCompleted {
			t.Errorf("%s: 没有写进这次的进度: %+v", r.name, b)
		}
		if time.Since(a.PlayedAt) > time.Minute || time.Since(b.PlayedAt) > time.Minute {
			t.Errorf("%s: 播放时间应刷新为现在, 按主键 %v, 撞键 %v", r.name, a.PlayedAt, b.PlayedAt)
		}
	}
}

// 开始播放撞上已有进度的那一集: 只刷新播放时间, 进度和完成标记不动。
func Test落库_开始播放撞键不动进度(t *testing.T) {
	db := openHistoryTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	const mediaID = 990111
	if err := repo.InsertProgress(ctx, progressRow(user, mediaID, 1, 1390, 1400)); err != nil {
		t.Fatal(err)
	}
	setPlayedAt(t, db, user, mediaID, time.Now().Add(-48*time.Hour))

	if err := repo.InsertPlay(ctx, &History{UserID: user, MediaType: mediatype.Anime, MediaID: mediaID, Episode: 1}); err != nil {
		t.Fatal(err)
	}
	rows := historyRowsOf(t, db, user, mediatype.Anime, mediaID)
	got := rows[1]
	if len(rows) != 1 || got.WatchDuration != 1390 || got.TotalDuration != 1400 || !got.IsCompleted || got.ProgressPercent < 99 {
		t.Errorf("进度被动了: %+v", rows)
	}
	if time.Since(got.PlayedAt) > time.Minute {
		t.Errorf("播放时间应刷新为现在, 实际 %v", got.PlayedAt)
	}
}

// ⭐ 同一集第一次上报时并发来 (多个请求都没查到这一集): 只有一行, 且这一行是某一次上报的完整内容;
// 随后的一次上报覆盖它。
func Test落库_并发首次上报只有一行(t *testing.T) {
	db := openHistoryTestDB(t)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	const mediaID, total, writers = 990121, 1000, 16

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			<-start
			if i%4 == 0 {
				if err := svc.RecordPlay(ctx, user, mediatype.Anime, mediaID, 3); err != nil {
					t.Errorf("开始播放: %v", err)
				}
				return
			}
			if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, mediaID, 3, int32(100+i), total); err != nil {
				t.Errorf("上报: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	var rows []History
	if err := db.Where("user_id = ? AND media_id = ?", user, mediaID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("应只有 1 行, 实际 %d 行", len(rows))
	}
	// 每次上报的秒数不同, 百分比由秒数算出: 两者对得上, 说明这一行没有混进两次上报的内容 (库里存两位小数)
	if got := rows[0]; got.WatchDuration <= 100 || math.Abs(got.ProgressPercent-float64(got.WatchDuration)/total*100) > 0.005 {
		t.Errorf("这一行应是某一次上报的完整内容, 实际 %+v", got)
	}

	if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, mediaID, 3, 555, total); err != nil {
		t.Fatal(err)
	}
	if got := historyRowsOf(t, db, user, mediatype.Anime, mediaID)[3]; got.WatchDuration != 555 {
		t.Errorf("进度应是最后一次的 555, 实际 %d", got.WatchDuration)
	}
}

// 不同的集、作品、类型、用户互不影响: 撞键只认这四项全相同。
func Test落库_撞键只认同一集(t *testing.T) {
	db := openHistoryTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	one, two := newHistoryTestUser(t, db), newHistoryTestUser(t, db)
	const mediaID = 990131
	base := progressRow(one, mediaID, 1, 100, 1000)
	otherEpisode, otherMedia := progressRow(one, mediaID, 2, 200, 1000), progressRow(one, mediaID+1, 1, 300, 1000)
	otherType, otherUser := progressRow(one, mediaID, 1, 400, 1000), progressRow(two, mediaID, 1, 500, 1000)
	otherType.MediaType = mediatype.Movie
	for _, h := range []*History{base, otherEpisode, otherMedia, otherType, otherUser} {
		if err := repo.InsertProgress(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	if got := historyRowsOf(t, db, one, mediatype.Anime, mediaID); len(got) != 2 || got[1].WatchDuration != 100 || got[2].WatchDuration != 200 {
		t.Errorf("同一部的两集应各自保存, 实际 %+v", got)
	}
	for _, c := range []struct {
		user    binuuid.ID
		media   string
		mediaID int64
		want    int32
	}{{one, mediatype.Anime, mediaID + 1, 300}, {one, mediatype.Movie, mediaID, 400}, {two, mediatype.Anime, mediaID, 500}} {
		if got := historyRowsOf(t, db, c.user, c.media, c.mediaID)[1].WatchDuration; got != c.want {
			t.Errorf("%s/%d 的进度 = %d, 期望 %d", c.media, c.mediaID, got, c.want)
		}
	}
}

// 库里还没有唯一键: 同一条语句照常工作, 与普通新增一样; 换集、续播、重复上报都是一集一行。
func Test落库_没有唯一键时照常工作(t *testing.T) {
	db := openHistoryWithoutUniqueKey(t)
	svc := NewService(NewRepository(db), emptyMediaClient{}, nil)
	ctx := context.Background()
	user := newHistoryTestUser(t, db)
	const mediaID = 990141
	for _, report := range [][2]int32{{1, 100}, {1, 110}, {2, 20}, {1, 120}} {
		if err := svc.RecordPlay(ctx, user, mediatype.Anime, mediaID, report[0]); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.UpdateProgress(ctx, user, mediatype.Anime, mediaID, report[0], report[1], 1000); err != nil {
			t.Fatal(err)
		}
	}
	rows := historyRowsOf(t, db, user, mediatype.Anime, mediaID)
	if len(rows) != 2 || rows[1].WatchDuration != 120 || rows[2].WatchDuration != 20 {
		t.Errorf("应是第 1 集 120 秒、第 2 集 20 秒共 2 行, 实际 %+v", rows)
	}
}

// 落库测试的库必须有唯一键 (由 schema.sql 建): 没有的话上面几条测的就不是撞键。
func Test落库_测试库有唯一键(t *testing.T) {
	db := openHistoryTestDB(t)
	if !db.Migrator().HasIndex(&History{}, uniqueKeyName) {
		t.Fatalf("history 表没有唯一键 %s", uniqueKeyName)
	}
}
