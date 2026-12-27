package repository

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/akasha/pkg/idp/account"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

func insertSession(t *testing.T, db *gorm.DB, userID binuuid.ID, createdAt time.Time) int64 {
	t.Helper()
	res := db.Exec("INSERT INTO user_sessions (user_id, expires_at, created_at, is_valid) VALUES (?, ?, ?, 1)", userID, time.Now().Add(24*time.Hour), createdAt)
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	return countRows(t, db, "user_sessions", "user_id = ?", userID)
}

// 踢全部、踢其它、踢某一刻之前建的 (分批); 都只动该动的。
func TestSessionRevoker(t *testing.T) {
	db, ctx := testdb.OpenIsolated(t, "user_sessions"), context.Background()
	revoker := NewSessionRevoker(db)
	live := func(id binuuid.ID) int64 {
		return countRows(t, db, "user_sessions", "user_id = ? AND is_valid = 1", id)
	}
	one, two := binuuid.MustNew(), binuuid.MustNew()
	now := time.Now().Truncate(time.Second)
	for range 3 {
		insertSession(t, db, one, now)
	}
	insertSession(t, db, two, now)

	var keep string
	if err := db.Raw("SELECT MIN(id) FROM user_sessions WHERE user_id = ?", one).Scan(&keep).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := revoker.RevokeOtherSessions(ctx, account.UserID(one.String()), keep); err != nil || n != 2 || live(one) != 1 || live(two) != 1 {
		t.Fatalf("踢其它: %d %v, 剩 %d", n, err, live(one))
	}
	if n, err := revoker.RevokeUserSessions(ctx, account.UserID(one.String())); err != nil || n != 1 || live(one) != 0 || live(two) != 1 {
		t.Fatalf("踢全部: %d %v, 剩 %d", n, err, live(one))
	}
	if _, err := revoker.RevokeUserSessions(ctx, ""); err == nil {
		t.Error("空编号应报错, 不能当成谁都踢")
	}

	if err := db.Exec("INSERT INTO user_sessions (user_id, expires_at, created_at, is_valid) SELECT ?, ?, ?, 1 FROM (SELECT 1 FROM information_schema.columns LIMIT ?) x",
		one, now.Add(24*time.Hour), now.Add(-time.Hour), revokeBatch*2+10).Error; err != nil {
		t.Fatal(err)
	}
	before := live(one)
	if before != revokeBatch*2+10 {
		t.Fatalf("要验分批, 只造出了 %d 条", before)
	}
	if n, err := revoker.RevokeSessionsCreatedBefore(ctx, now); err != nil || int64(n) != before || live(one) != 0 || live(two) != 1 {
		t.Errorf("踢某一刻之前的: %d %v, 剩 %d 与 %d", n, err, live(one), live(two))
	}
}

// 会话的来历: 只给本人的、有效的、记过认证时刻的; 时刻往下取整; 不是第三方登录的上游存 NULL。
func TestSessionOrigin_存取(t *testing.T) {
	db := openTestDB(t)
	ctx, user := context.Background(), binuuid.MustNew()
	t.Cleanup(func() { db.Exec("DELETE FROM user_sessions WHERE user_id = ?", user) })
	store, sessions := NewSessionStore(db), NewSessionRepository(db)
	at := time.Date(2030, 1, 2, 12, 0, 0, 900_000_000, time.UTC)
	start := func(ctx context.Context, hash byte) string {
		t.Helper()
		rec, err := store.Create(ctx, localauth.SessionRecord{UserID: user.String(), CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}, append(make([]byte, 31), hash))
		if err != nil {
			t.Fatal(err)
		}
		return rec.ID
	}
	local := start(WithSessionOrigin(ctx, SessionOrigin{AuthenticatedAt: at}), 1)
	social := start(WithSessionOrigin(ctx, SessionOrigin{AuthenticatedAt: at, Upstream: "google"}), 2)
	unknown := start(ctx, 3)

	for id, want := range map[string]SessionOrigin{local: {AuthenticatedAt: at.Truncate(time.Second)}, social: {AuthenticatedAt: at.Truncate(time.Second), Upstream: "google"}} {
		got, found, err := sessions.FindOrigin(ctx, user, id)
		if err != nil || !found || !got.AuthenticatedAt.Equal(want.AuthenticatedAt) || got.Upstream != want.Upstream {
			t.Errorf("得到 %+v %v %v, 期望 %+v", got, found, err, want)
		}
	}
	if countRows(t, db, "user_sessions", "id = ? AND upstream IS NULL", local) != 1 {
		t.Error("不是第三方登录的, 上游应存 NULL")
	}
	if err := store.RevokeByID(ctx, user.String(), social); err != nil {
		t.Fatal(err)
	}
	for name, ask := range map[string]func() (SessionOrigin, bool, error){
		"没记过认证时刻": func() (SessionOrigin, bool, error) { return sessions.FindOrigin(ctx, user, unknown) },
		"别人的":     func() (SessionOrigin, bool, error) { return sessions.FindOrigin(ctx, binuuid.MustNew(), local) },
		"已失效的":    func() (SessionOrigin, bool, error) { return sessions.FindOrigin(ctx, user, social) },
	} {
		if got, found, err := ask(); err != nil || found {
			t.Errorf("%s: 应当没有, 得到 %+v %v %v", name, got, found, err)
		}
	}
}
