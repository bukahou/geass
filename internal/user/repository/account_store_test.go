package repository

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// account_store_test.go —— 把 18.3.2 / 18.3.3 / 18.3.5 从「碰巧没人改」变成【钉死】。
//
// 此前这三条靠的是 GetByEmail 恰好只查 email 列。没有测试, 谁给它加一句
// `OR upstream_email = ?` 都不会有任何症状 —— 直到联邦账号被凭空装上口令。
// 无 GEASS_TEST_DB_DSN 时跳过。

func TestAccountStore_恢复地址只认email列(t *testing.T) {
	db := openSchemaTestDB(t)
	ctx := context.Background()
	store := NewAccountStore(db)
	users := NewUserRepository(db)

	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	mk := func(name string, email *string, verified bool, upstream string) binuuid.ID {
		id := binuuid.MustNew()
		if err := users.Insert(ctx, &model.User{Kind: model.KindLocal, ID: id, Username: name + tag, Email: email,
			EmailVerified: verified, UpstreamEmail: upstream, Status: model.StatusActive}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Exec("DELETE FROM users WHERE id = ?", id) })
		return id
	}
	vAddr := "verified_" + tag + "@example.invalid"
	uAddr := "unverified_" + tag + "@example.invalid"
	upAddr := "upstream_" + tag + "@example.invalid"
	verifiedID := mk("v", &vAddr, true, "")
	mk("u", &uAddr, false, "")
	fedID := mk("f", nil, false, upAddr) // 联邦账号: email NULL, 只有 upstream_email

	t.Run("已验证地址 → 找到", func(t *testing.T) {
		id, found, err := store.UserByVerifiedAddress(ctx, vAddr)
		if err != nil || !found || id != verifiedID.String() {
			t.Fatalf("应找到, got id=%s found=%v err=%v", id, found, err)
		}
	})
	t.Run("⛔ 未验证地址 → 找不到 (18.3.1)", func(t *testing.T) {
		if _, found, _ := store.UserByVerifiedAddress(ctx, uAddr); found {
			t.Fatal("⛔ 未验证的地址被当成了恢复地址 —— 重置码会发往一个没人证明过归属的地址")
		}
	})
	t.Run("⛔ upstream_email 永不作为恢复地址 (18.3.3 / 18.3.5)", func(t *testing.T) {
		if _, found, _ := store.UserByVerifiedAddress(ctx, upAddr); found {
			t.Fatal("⛔ 按 upstream_email 查到了用户 —— 那是上游的说法, 不是本应用验证过的")
		}
		if addr, found, _ := store.VerifiedRecoveryAddress(ctx, fedID.String()); found {
			t.Fatalf("⛔ 联邦账号被解析出恢复地址 %q —— 18.3.2: 没有已验证地址 = 找回不可用", addr)
		}
	})
}

func TestAccountStore_建号(t *testing.T) {
	db := openSchemaTestDB(t)
	ctx := context.Background()
	store := NewAccountStore(db)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)

	id, err := store.CreateAccount(ctx, localauth.NewAccount{
		Username: "reg" + tag, Email: "reg" + tag + "@example.invalid", PasswordHash: "$2a$04$x", DisplayName: "n",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("DELETE FROM users WHERE id = ?", id) })

	u, _ := NewUserRepository(db).GetByID(ctx, mustParseID(t, id))
	if u.Status != model.StatusActive {
		t.Error("⛔ Status 没显式设成 Active —— 零值是 Inactive(刻意的), 漏设 = 新用户登不进去")
	}
	if u.Kind != model.KindLocal {
		t.Errorf("账号种类 = %d, 期望本地 (%d)", u.Kind, model.KindLocal)
	}
	if !u.EmailVerified {
		t.Error("验证码已证明邮箱归属, email_verified 应为 1")
	}
	var perms int64
	db.Raw("SELECT COUNT(*) FROM user_permissions WHERE user_id = ?", mustParseID(t, id)).Scan(&perms)
	if perms != 0 {
		t.Errorf("⛔ 注册给了 %d 条权限 —— 注册即『有 user_id 无权限』", perms)
	}

	// 唯一冲突 → 业务码, 不是 500
	// ⚠️ 下面两次建号【期望失败】, 但若唯一索引没拦住就会留下真实的用户行 ——
	// 那正是要发现的缺陷, 所以先登记清理再调用, 不能等断言过了才清。
	t.Cleanup(func() {
		db.Exec("DELETE FROM users WHERE username IN (?, ?) OR email IN (?, ?)",
			"reg"+tag, "other"+tag, "reg"+tag+"@example.invalid", "other"+tag+"@example.invalid")
	})
	_, err = store.CreateAccount(ctx, localauth.NewAccount{Username: "reg" + tag, Email: "other" + tag + "@example.invalid", PasswordHash: "x"})
	if localauth.CodeOf(err) != localauth.CodeUsernameTaken {
		t.Errorf("用户名冲突应为 CodeUsernameTaken, got %v", err)
	}
	_, err = store.CreateAccount(ctx, localauth.NewAccount{Username: "other" + tag, Email: "reg" + tag + "@example.invalid", PasswordHash: "x"})
	if localauth.CodeOf(err) != localauth.CodeEmailTaken {
		t.Errorf("邮箱冲突应为 CodeEmailTaken, got %v", err)
	}
}

func mustParseID(t *testing.T, s string) binuuid.ID {
	t.Helper()
	id, err := binuuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
