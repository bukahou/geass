package repository

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// 近期认证写回认证时刻: 只写自己的、登录中的那一条。
//
// ⚠️ 不能动最近活动的时刻: 续期的重用宽限按它算「什么时候换下的」, 推后它, 被偷走的旧令牌就能多用一段时间。
func TestMarkAuthenticated(t *testing.T) {
	db, store, rec := graceStore(t)
	sessions, ctx := NewSessionRepository(db), context.Background()
	owner, err := binuuid.Parse(rec.UserID)
	if err != nil {
		t.Fatal(err)
	}
	rotatedAgo(t, db, rec.ID, testGrace+5*time.Second)
	at := time.Now()
	for _, step := range []string{"第一次", "同一秒里再来一次"} {
		if marked, err := sessions.MarkAuthenticated(ctx, owner, rec.ID, at); err != nil || !marked {
			t.Fatalf("%s: %v %v", step, marked, err)
		}
	}
	origin, found, err := sessions.FindOrigin(ctx, owner, rec.ID)
	if err != nil || !found || !origin.AuthenticatedAt.Equal(at.Truncate(time.Second)) {
		t.Errorf("认证时刻 %v (%v %v), 应是 %v", origin.AuthenticatedAt, found, err, at.Truncate(time.Second))
	}
	mustRotate(t, store, "t1", "t3", localauth.RotateReplayed) // 宽限早就过了, 没有因此延长

	if marked, err := sessions.MarkAuthenticated(ctx, binuuid.MustNew(), rec.ID, at); err != nil || marked {
		t.Errorf("别人的会话写进去了: %v %v", marked, err)
	}
	if err := db.Exec("UPDATE user_sessions SET is_valid = 0 WHERE id = ?", rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if marked, err := sessions.MarkAuthenticated(ctx, owner, rec.ID, at.Add(time.Minute)); err != nil || marked {
		t.Errorf("已退出的会话写进去了: %v %v", marked, err)
	}
}
