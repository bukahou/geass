package favorite

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: ratings 表的「同一分数重复设 = 行没变」靠 MySQL 协议的影响行数 (0 / 1 / 2) 与 DB 维护的 updated_at,
// 内存假实现验不到这两件事, 只有真写一次才看得见。连库方式见 internal/testdb。

func newRatingTestUser(t *testing.T, db *gorm.DB) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Where("user_id = ?", id).Delete(&Rating{}).Error; err != nil {
			t.Errorf("清理测试行失败: %v", err)
		}
	})
	return id
}

func loadRating(t *testing.T, db *gorm.DB, user binuuid.ID, mediaID int64) *Rating {
	t.Helper()
	var rows []*Rating
	if err := db.Where("user_id = ? AND media_type = ? AND media_id = ?", user, mediatype.Voice, mediaID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

// ⭐ 打分 → 同分重复设 (unchanged, updated_at 不变) → 改分 (updated_at 前进) → 清掉 → 再清 (not_rated)。
// 时间由 DB 按会话时区写入: created_at 与 Go 的当前时刻相差应在一分钟内 (时区错了会差 9 小时)。
func Test落库_评分打分改分清掉(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	user := newRatingTestUser(t, db)
	svc := NewRatingService(NewRatingRepository(db))
	const mediaID = 990701

	r, err := svc.SetRating(ctx, user, mediatype.Voice, mediaID, 3)
	if err != nil || r.Unchanged {
		t.Fatalf("首次打分应写入, 实际 %+v err=%v", r, err)
	}
	row := loadRating(t, db, user, mediaID)
	if row == nil || row.Stars != 3 {
		t.Fatalf("库里应有 3 星, 实际 %+v", row)
	}
	if d := time.Since(row.CreatedAt); d < -time.Minute || d > time.Minute {
		t.Fatalf("created_at 应是现在 (相差 %v): 会话时区与读取时区不一致?", d)
	}
	first := row.UpdatedAt

	time.Sleep(1100 * time.Millisecond) // datetime 精度是秒: 隔开一秒, 改了的话 updated_at 才看得出来
	r, err = svc.SetRating(ctx, user, mediatype.Voice, mediaID, 3)
	if err != nil || !r.Unchanged {
		t.Fatalf("重复设同一分数应回 unchanged, 实际 %+v err=%v", r, err)
	}
	if row = loadRating(t, db, user, mediaID); !row.UpdatedAt.Equal(first) {
		t.Fatalf("同分重复设不该改 updated_at: %v → %v", first, row.UpdatedAt)
	}

	r, err = svc.SetRating(ctx, user, mediatype.Voice, mediaID, 5)
	if err != nil || r.Unchanged {
		t.Fatalf("改分应是改动, 实际 %+v err=%v", r, err)
	}
	row = loadRating(t, db, user, mediaID)
	if row.Stars != 5 || !row.UpdatedAt.After(first) || !row.CreatedAt.Equal(first) {
		t.Fatalf("改分后应 5 星、updated_at 前进、created_at 不变, 实际 %+v (first=%v)", row, first)
	}

	got, err := svc.CheckRatings(ctx, user, mediatype.Voice, []int64{mediaID, mediaID + 1})
	if err != nil || len(got) != 1 || got[0].MediaID != mediaID || got[0].Stars != 5 {
		t.Fatalf("批量查应只回这一部 5 星, 实际 %+v err=%v", got, err)
	}

	notRated, err := svc.ClearRating(ctx, user, mediatype.Voice, mediaID)
	if err != nil || notRated {
		t.Fatalf("清掉已有评分应是改动, 实际 notRated=%v err=%v", notRated, err)
	}
	if row = loadRating(t, db, user, mediaID); row != nil {
		t.Fatalf("清掉后库里不该还有, 实际 %+v", row)
	}
	notRated, err = svc.ClearRating(ctx, user, mediatype.Voice, mediaID)
	if err != nil || !notRated {
		t.Fatalf("再清一次应回 not_rated, 实际 notRated=%v err=%v", notRated, err)
	}
}

// 只看得到、改得到自己的评分: 另一个用户给同一部打分 / 清掉, 不影响这个用户的那一行。
func Test落库_评分按用户隔离(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	alice := newRatingTestUser(t, db)
	bob := newRatingTestUser(t, db)
	svc := NewRatingService(NewRatingRepository(db))
	const mediaID = 990702

	if _, err := svc.SetRating(ctx, alice, mediatype.Voice, mediaID, 4); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.CheckRatings(ctx, bob, mediatype.Voice, []int64{mediaID}); err != nil || len(got) != 0 {
		t.Fatalf("bob 不该看到 alice 的评分, 实际 %+v err=%v", got, err)
	}
	if r, err := svc.SetRating(ctx, bob, mediatype.Voice, mediaID, 1); err != nil || r.Unchanged {
		t.Fatalf("bob 打自己的分应写入新行, 实际 %+v err=%v", r, err)
	}
	if notRated, err := svc.ClearRating(ctx, bob, mediatype.Voice, mediaID); err != nil || notRated {
		t.Fatalf("bob 清自己的分, 实际 notRated=%v err=%v", notRated, err)
	}
	if row := loadRating(t, db, alice, mediaID); row == nil || row.Stars != 4 {
		t.Fatalf("alice 的 4 星应不受影响, 实际 %+v", row)
	}
}
