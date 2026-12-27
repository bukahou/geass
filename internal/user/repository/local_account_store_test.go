package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/localaccounttest"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 内核的契约用固定的用户名与邮箱, 每个子测试要一张干净的表 ⇒ 用只属于这个测试的库, 开跑前清空。
func emptyUsers(t *testing.T, db *gorm.DB) *gorm.DB {
	t.Helper()
	for _, table := range []string{"users", "identities"} {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func seedLocal(db *gorm.DB) func(context.Context, string, string, bool) (account.UserID, error) {
	return func(ctx context.Context, username, email string, verified bool) (account.UserID, error) {
		return NewLocalAccountStore(db).CreateLocalUser(ctx, localaccount.NewLocalUser{Username: username, Email: email, EmailVerified: verified})
	}
}

// seedThirdParty 走第三方登录建号的那条路。
func seedThirdParty(db *gorm.DB) func(context.Context, string, string, bool) (account.UserID, error) {
	return func(ctx context.Context, username, email string, verified bool) (account.UserID, error) {
		u := &account.User{Username: username, Email: email, EmailVerified: verified, Enabled: true, InternalID: "ik-" + username}
		err := NewSocialAccountStore(db).CreateUserWithIdentity(ctx, u, &account.FederatedIdentity{Provider: "google", Subject: "sub-" + username})
		return u.ID, err
	}
}

func TestLocalAccountStore_满足内核的契约(t *testing.T) {
	db := testdb.OpenIsolated(t, "users", "identities")
	t.Run("只看得见本地账号", func(t *testing.T) {
		localaccounttest.RunLocalView(t, func(t *testing.T) localaccounttest.LocalViewFixture {
			store := NewLocalAccountStore(emptyUsers(t, db))
			return localaccounttest.LocalViewFixture{Users: store, Identifiers: store, SeedLocal: seedLocal(db), SeedThirdParty: seedThirdParty(db)}
		})
	})
	t.Run("标识", func(t *testing.T) {
		localaccounttest.RunIdentifierStore(t, func(t *testing.T) localaccounttest.IdentifierFixture {
			return localaccounttest.IdentifierFixture{Store: NewLocalAccountStore(emptyUsers(t, db)), Seed: seedLocal(db)}
		})
	})
}

func TestLocalAccountStore_口令满足内核的契约(t *testing.T) {
	db := openTestDB(t) // 要并发写, 不能用只有一条连接的隔离库
	tag := fmt.Sprintf("pwd%d", time.Now().UnixNano())
	t.Cleanup(func() { db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%") })
	n := 0
	localaccounttest.RunPasswordStore(t, func(t *testing.T) localaccounttest.PasswordFixture {
		return localaccounttest.PasswordFixture{Store: NewLocalAccountStore(db), Seed: func(ctx context.Context) (account.UserID, error) {
			n++
			return seedLocal(db)(ctx, fmt.Sprintf("%s_%d", tag, n), "", false)
		}}
	})
}

// 编号是空串、或不像自己的编号: 当「没有这个人」, 不报错 —— 报错的话, 输错用户名会变成「服务出错」。
func TestLocalAccountStore_认不出的编号当作没有这个人(t *testing.T) {
	store, ctx := NewLocalAccountStore(openTestDB(t)), context.Background()
	for _, id := range []account.UserID{"", " ", "0", "not-a-uuid", account.UserID(binuuid.Nil.String()), account.UserID(binuuid.MustNew().String())} {
		if u, err := store.GetLocalUser(ctx, id); u != nil || err != nil {
			t.Errorf("编号 %q 读用户: (%v, %v)", id, u, err)
		}
		if ids, err := store.ListIdentifiers(ctx, id); len(ids) != 0 || err != nil {
			t.Errorf("编号 %q 列标识: (%v, %v)", id, ids, err)
		}
		if rec, err := store.LoadPassword(ctx, id); rec != (localaccount.PasswordRecord{}) || err != nil {
			t.Errorf("编号 %q 读口令: (%v, %v)", id, rec, err)
		}
		if ok, err := store.SavePassword(ctx, id, "", localaccount.PasswordRecord{Hash: "x"}); ok || err != nil {
			t.Errorf("编号 %q 写口令: (%v, %v)", id, ok, err)
		}
	}
}

// 「查失败」不能当成「没有」, 空编号也要真的查一次: 库断开时登录要报服务出错, 不能说用户名不对。
func TestLocalAccountStore_查失败返回错误(t *testing.T) {
	store := NewLocalAccountStore(openTestDB(t))
	broken, cancel := context.WithCancel(context.Background())
	cancel()
	for _, id := range []account.UserID{"", "not-a-uuid", account.UserID(binuuid.MustNew().String())} {
		if _, err := store.GetLocalUser(broken, id); err == nil {
			t.Errorf("编号 %q 读用户: 没有报错", id)
		}
		if _, err := store.ListIdentifiers(broken, id); err == nil {
			t.Errorf("编号 %q 列标识: 没有报错", id)
		}
		if _, err := store.LoadPassword(broken, id); err == nil {
			t.Errorf("编号 %q 读口令: 没有报错", id)
		}
	}
	if _, _, err := store.FindByIdentifier(broken, localaccount.Identifier{Kind: localaccount.IdentifierUsername, Value: "nobody"}); err == nil {
		t.Error("按用户名找人: 没有报错")
	}
}

func localTag(t *testing.T, db *gorm.DB) string {
	t.Helper()
	tag := fmt.Sprintf("loc%d", time.Now().UnixNano())
	t.Cleanup(func() {
		db.Exec("DELETE FROM identities WHERE subject LIKE ?", "sub-"+tag+"%")
		db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%")
	})
	return tag
}

// 建号: 正常、本地账号、没有口令 (是 NULL 不是空串)、没给名字的用用户名; 撞用户名 (含第三方账号占着的) 与撞邮箱分得开。
func TestLocalAccountStore_建号(t *testing.T) {
	db := openTestDB(t)
	store, tag, ctx := NewLocalAccountStore(db), localTag(t, db), context.Background()
	id, err := store.CreateLocalUser(ctx, localaccount.NewLocalUser{Username: tag + "a", Email: tag + "@example.com", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	var row model.User
	if err := db.Take(&row, "username = ?", tag+"a").Error; err != nil {
		t.Fatal(err)
	}
	if row.ID.String() != string(id) || row.Kind != model.KindLocal || row.PasswordHash != nil || row.PasswordChangedAt != nil || row.MustChange ||
		row.DisplayName != tag+"a" || !row.EmailVerified || row.Status != model.StatusActive || row.InternalID != nil {
		t.Errorf("建出来的行不对: %+v", row)
	}
	if u, err := store.GetLocalUser(ctx, id); err != nil || !u.Usable() {
		t.Errorf("新账号应能用: %+v %v", u, err)
	}

	if _, err := seedThirdParty(db)(ctx, tag+"g", tag+"@example.com", true); err != nil { // 同一个邮箱, 第三方账号
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		in   localaccount.NewLocalUser
		want localaccount.Code
	}{
		"撞本地账号的用户名":  {localaccount.NewLocalUser{Username: strings.ToUpper(tag + "a")}, localaccount.CodeUsernameTaken},
		"撞第三方账号的用户名": {localaccount.NewLocalUser{Username: tag + "g", Email: tag + "g@example.com"}, localaccount.CodeUsernameTaken},
		"撞邮箱":        {localaccount.NewLocalUser{Username: tag + "b", Email: strings.ToUpper(tag) + "@example.com"}, localaccount.CodeEmailTaken},
	} {
		if _, err := store.CreateLocalUser(ctx, tc.in); localaccount.CodeOf(err) != tc.want {
			t.Errorf("%s: 得到 %v, 期望 %s", name, err, tc.want)
		}
	}
	// 没有邮箱的存 NULL: 存空串的话, 第二个没有邮箱的账号就建不出来
	for _, suffix := range []string{"c", "d"} {
		if _, err := store.CreateLocalUser(ctx, localaccount.NewLocalUser{Username: tag + suffix}); err != nil {
			t.Errorf("没有邮箱的账号建不出来: %v", err)
		}
	}
}

// 停用与软删的: 按名字还找得到 (名字还占着), 但不能用。
func TestLocalAccountStore_停用与软删不能登录(t *testing.T) {
	db := openTestDB(t)
	store, tag, ctx := NewLocalAccountStore(db), localTag(t, db), context.Background()
	for suffix, change := range map[string]map[string]any{"banned": {"status": model.StatusBanned}, "inactive": {"status": model.StatusInactive}, "deleted": {"deleted_at": time.Now()}} {
		id, err := seedLocal(db)(ctx, tag+suffix, "", false)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.User{}).Where("username = ?", tag+suffix).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
		if owner, found, err := store.FindByIdentifier(ctx, localaccount.Identifier{Kind: localaccount.IdentifierUsername, Value: tag + suffix}); err != nil || !found || owner.UserID != id {
			t.Errorf("%s: 名字还占着, 应找得到: %v %v %v", suffix, owner, found, err)
		}
		if u, err := store.GetLocalUser(ctx, id); err != nil || u == nil || u.Usable() {
			t.Errorf("%s: 应读得到而不能用: %+v %v", suffix, u, err)
		}
	}
}

// 改口令的时刻往下取整到秒: 交给数据库四舍五入的话, 可能晚于紧接着建的会话, 本人改完就掉线。
func TestLocalAccountStore_修改时刻往下取整(t *testing.T) {
	db := openTestDB(t)
	store, tag, ctx := NewLocalAccountStore(db), localTag(t, db), context.Background()
	id, err := seedLocal(db)(ctx, tag, "", false)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2030, 1, 2, 12, 0, 0, 900_000_000, time.UTC)
	if ok, err := store.SavePassword(ctx, id, "", localaccount.PasswordRecord{Hash: "h", ChangedAt: at}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if rec, _ := store.LoadPassword(ctx, id); !rec.ChangedAt.Equal(at.Truncate(time.Second)) {
		t.Errorf("存成了 %v, 期望 %v", rec.ChangedAt, at.Truncate(time.Second))
	}
}

// 旧哈希按字节比较: 只差大小写的不是同一份 (列的排序规则不分大小写)。
func TestLocalAccountStore_旧哈希按字节比较(t *testing.T) {
	db := openTestDB(t)
	store, tag, ctx := NewLocalAccountStore(db), localTag(t, db), context.Background()
	id, err := seedLocal(db)(ctx, tag, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := store.SavePassword(ctx, id, "", localaccount.PasswordRecord{Hash: "$2a$10$AbCdEf"}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, other := range []string{"$2a$10$abcdef", "$2a$10$AbCdEf ", "$2a$10$ÁbCdEf"} {
		if ok, err := store.SavePassword(ctx, id, other, localaccount.PasswordRecord{Hash: "x"}); err != nil || ok {
			t.Errorf("旧哈希 %q 不该对得上: %v %v", other, ok, err)
		}
		if ok, err := store.UpgradePasswordHash(ctx, id, other, "x"); err != nil || ok {
			t.Errorf("升级时旧哈希 %q 不该对得上: %v %v", other, ok, err)
		}
	}
	if ok, err := store.UpgradePasswordHash(ctx, id, "$2a$10$AbCdEf", "$argon2id$new"); err != nil || !ok {
		t.Errorf("对照: 同一份应换得掉: %v %v", ok, err)
	}
}
