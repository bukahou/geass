package repository

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/gokit/localauth"
)

// ⭐ Rotate 里会失败的读都在 UPDATE 之前: 读失败时旧哈希原样有效。
//
// 反过来 (先 UPDATE 后读回) 时, 读回失败的那一刻旧哈希已经进了 prev 列, 却只能报存储故障 ——
// 客户端照约定拿旧 token 重试, 命中 prev 被判成重放, 该用户全部会话被吊销。
//
// 故障用 GORM 的查询回调注入: 只作用于 SELECT, UPDATE 不受影响 (testdb.Open 每次是独立的 *gorm.DB,
// 回调不会漏到别的测试)。
func TestSessionStore_轮换读失败不动旧哈希(t *testing.T) {
	db := openTestDB(t)
	cleanStoretestRows(t, db)
	t.Cleanup(func() { cleanStoretestRows(t, db) })
	store := NewSessionStore(db)
	ctx := context.Background()

	now := time.Now()
	oldHash, newHash := localauth.HashRefreshToken("rotate-old"), localauth.HashRefreshToken("rotate-new")
	created, err := store.Create(ctx, localauth.SessionRecord{
		UserID: storetestUserID("u1"), CreatedAt: now, LastActiveAt: now, ExpiresAt: now.Add(time.Hour),
	}, oldHash)
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("注入的读故障")
	var failReads atomic.Bool
	failReads.Store(true)
	if err := db.Callback().Query().Before("gorm:query").Register("test:fail_reads", func(tx *gorm.DB) {
		if failReads.Load() {
			_ = tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}

	exp := time.Now().Truncate(time.Second).Add(2 * time.Hour)
	if _, _, err := store.Rotate(ctx, oldHash, newHash, exp); !errors.Is(err, injected) {
		t.Fatalf("读失败应原样报出, 实际 %v", err)
	}
	failReads.Store(false)

	if _, found, err := store.FindByHash(ctx, oldHash); err != nil || !found {
		t.Fatalf("⛔ 读失败之后旧哈希不再有效 (found=%v err=%v) —— 写发生在会失败的读之前", found, err)
	}
	if _, found, _ := store.FindByHash(ctx, newHash); found {
		t.Fatal("读失败时不该写入新哈希")
	}

	// 故障过去后照常轮换; 返回值是轮换之后的这条会话 (由先读出的行组装, 不再读回)。
	got, out, err := store.Rotate(ctx, oldHash, newHash, exp)
	if err != nil || out != localauth.RotateRotated {
		t.Fatalf("应 Rotated: out=%v err=%v", out, err)
	}
	if got.ID != created.ID || got.UserID != storetestUserID("u1") || !got.ExpiresAt.Equal(exp) {
		t.Fatalf("返回的记录不对: %+v (期望 id=%s exp=%v)", got, created.ID, exp)
	}
	if got.CreatedAt.Sub(created.CreatedAt).Abs() > time.Second { // 库里 datetime 到秒
		t.Fatalf("CreatedAt 应是建会话时的值, 实际 %v (建时 %v)", got.CreatedAt, created.CreatedAt)
	}
	if _, found, _ := store.FindByHash(ctx, newHash); !found {
		t.Fatal("轮换后新哈希应命中")
	}
}
