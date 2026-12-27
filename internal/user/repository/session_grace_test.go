package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/gokit/localauth"
)

// 重用宽限: 续期的回答丢在路上时, 客户端手里只有刚被换下的那一把。
// 宽限内拿它再来 = 重新发一把; 过了宽限 = 重放, 照旧由守卫吊销全部会话。

const testGrace = time.Minute

func hashOf(name string) []byte { return localauth.HashRefreshToken("grace-" + name) }

// graceStore 建好一条会话 (令牌 t1) 并轮换过一次 (t1 → t2)
func graceStore(t *testing.T) (*gorm.DB, localauth.SessionStore, localauth.SessionRecord) {
	t.Helper()
	db := openTestDB(t)
	cleanStoretestRows(t, db)
	t.Cleanup(func() { cleanStoretestRows(t, db) })
	store := NewSessionStore(db, WithReuseGrace(testGrace))
	now := time.Now()
	rec, err := store.Create(context.Background(), localauth.SessionRecord{
		UserID: storetestUserID("u1"), CreatedAt: now, LastActiveAt: now, ExpiresAt: now.Add(time.Hour),
	}, hashOf("t1"))
	if err != nil {
		t.Fatal(err)
	}
	mustRotate(t, store, "t1", "t2", localauth.RotateRotated)
	return db, store, rec
}

func mustRotate(t *testing.T, store localauth.SessionStore, old, next string, want localauth.RotateOutcome) localauth.SessionRecord {
	t.Helper()
	rec, got, err := store.Rotate(context.Background(), hashOf(old), hashOf(next), time.Now().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("拿 %s 换 %s: 应是 %v, 实际 %v", old, next, want, got)
	}
	return rec
}

func usable(t *testing.T, store localauth.SessionStore, name string) bool {
	t.Helper()
	_, found, err := store.FindByHash(context.Background(), hashOf(name))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// rotatedAgo 把上一次轮换的时刻改到 d 之前
func rotatedAgo(t *testing.T, db *gorm.DB, id string, d time.Duration) {
	t.Helper()
	if err := db.Exec("UPDATE user_sessions SET last_active_at = ? WHERE id = ?", time.Now().Add(-d), id).Error; err != nil {
		t.Fatal(err)
	}
}

func TestSessionStore_宽限内旧令牌再来_重新发一把(t *testing.T) {
	_, store, created := graceStore(t)
	if !usable(t, store, "t1") {
		t.Fatal("宽限内旧令牌应查得到会话 (续期前的预查靠它)")
	}
	rec := mustRotate(t, store, "t1", "t3", localauth.RotateRotated)
	if rec.ID != created.ID || rec.UserID != created.UserID {
		t.Fatalf("应是同一条会话: %+v", rec)
	}
	if !usable(t, store, "t3") || usable(t, store, "t2") {
		t.Fatal("新发的应能用, 丢在路上的那一把应作废")
	}
	// 又丢了一次, 还在宽限内: 照样再发
	mustRotate(t, store, "t1", "t4", localauth.RotateRotated)
	// 拿到手之后照常续
	mustRotate(t, store, "t4", "t5", localauth.RotateRotated)
}

func TestSessionStore_宽限从换下那一刻算_不因再用而延长(t *testing.T) {
	db, store, rec := graceStore(t)
	rotatedAgo(t, db, rec.ID, testGrace-10*time.Second)
	mustRotate(t, store, "t1", "t3", localauth.RotateRotated)

	var row model.Session
	if err := db.Take(&row, rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if ago := time.Since(row.LastActiveAt); ago < testGrace-12*time.Second {
		t.Fatalf("⛔ 再用一次把轮换时刻推后了 (现在是 %v 前) —— 每分钟用一次就能一直用下去", ago)
	}
	rotatedAgo(t, db, rec.ID, testGrace+5*time.Second)
	if usable(t, store, "t1") {
		t.Fatal("过了宽限, 旧令牌不该再查得到会话")
	}
	replayed := mustRotate(t, store, "t1", "t6", localauth.RotateReplayed)
	if replayed.UserID != rec.UserID {
		t.Fatalf("重放要带上归属, 实际 %q", replayed.UserID)
	}
	if !usable(t, store, "t3") {
		t.Fatal("判成重放时不该动现在这一把 (吊销由守卫做)")
	}
}

func TestSessionStore_宽限只管刚换下的那一把(t *testing.T) {
	_, store, _ := graceStore(t)
	mustRotate(t, store, "t2", "t3", localauth.RotateRotated)
	mustRotate(t, store, "t1", "t9", localauth.RotateUnknown) // 再往前的认不出来, 与没有宽限时一样
	mustRotate(t, store, "t2", "t4", localauth.RotateRotated)
}

// 会话已经不在了 (退出、改密、过期): 不管拿来的是现在这一把还是刚换下的那一把, 都只是失效, ⛔ 不是重放 ——
// 判成重放会把这个人的全部会话吊掉: 一个标签页改了密码、换上新登录, 另一个标签页拿着更早的令牌去续期, 就把刚换上的也踢了。
func TestSessionStore_已退出或过期的会话不算重放(t *testing.T) {
	db, store, rec := graceStore(t)
	if err := db.Exec("UPDATE user_sessions SET is_valid = 0, last_active_at = ? WHERE id = ?", time.Now(), rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if usable(t, store, "t1") {
		t.Fatal("⛔ 已退出的会话被旧令牌带了回来")
	}
	for _, held := range []string{"t1", "t2"} {
		if got := mustRotate(t, store, held, "t3", localauth.RotateRevoked); got.UserID != rec.UserID {
			t.Errorf("%s: 要带上归属, 实际 %q", held, got.UserID)
		}
	}
	if err := db.Exec("UPDATE user_sessions SET is_valid = 1, expires_at = ?, last_active_at = ? WHERE id = ?", time.Now().Add(-time.Minute), time.Now(), rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if usable(t, store, "t1") {
		t.Fatal("⛔ 已过期的会话被旧令牌带了回来")
	}
	mustRotate(t, store, "t1", "t3", localauth.RotateRevoked)
}

func TestSessionStore_不设宽限时照旧判重放(t *testing.T) {
	db, _, _ := graceStore(t)
	strict := NewSessionStore(db)
	if usable(t, strict, "t1") {
		t.Fatal("没有宽限时旧令牌不该查得到会话")
	}
	mustRotate(t, strict, "t1", "t3", localauth.RotateReplayed)
}

// 几个请求同时拿旧令牌来 (标签页没锁住、重试撞在一起): 都不算重放。
func TestSessionStore_宽限内同时来几个都不算重放(t *testing.T) {
	_, store, _ := graceStore(t)
	const n = 8
	outs := make([]localauth.RotateOutcome, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, outs[i], errs[i] = store.Rotate(context.Background(), hashOf("t1"), hashOf("p"+string(rune('a'+i))), time.Now().Add(time.Hour))
		})
	}
	wg.Wait()
	live := 0
	for i := range n {
		if errs[i] != nil || outs[i] != localauth.RotateRotated {
			t.Errorf("第 %d 个: %v %v", i, outs[i], errs[i])
		}
		if usable(t, store, "p"+string(rune('a'+i))) {
			live++
		}
	}
	if live != 1 {
		t.Fatalf("最后只应有一把能用, 实际 %d", live)
	}
}

// 续期的回答丢了就去点「退出」: 手里只有刚被换下的那一把, 也要真的退出 —— 认得它续期, 就得认得它退出。
func TestSessionStore_拿刚换下的那一把退出(t *testing.T) {
	db, store, rec := graceStore(t)
	if err := store.RevokeByHash(context.Background(), hashOf("t1")); err != nil {
		t.Fatal(err)
	}
	if usable(t, store, "t1") || usable(t, store, "t2") {
		t.Fatal("⛔ 点了退出, 会话还在")
	}
	mustRotate(t, store, "t1", "t3", localauth.RotateRevoked)

	// 过了宽限的旧令牌不认: 它可能不在本人手里
	if err := db.Exec("UPDATE user_sessions SET is_valid = 1 WHERE id = ?", rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	rotatedAgo(t, db, rec.ID, testGrace+5*time.Second)
	if err := store.RevokeByHash(context.Background(), hashOf("t1")); err != nil {
		t.Fatal(err)
	}
	if !usable(t, store, "t2") {
		t.Fatal("过了宽限的旧令牌把会话退掉了")
	}
}
