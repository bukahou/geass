package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/account/accounttest"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// socialTag 一个用例独有的标记; 用户名与上游编号都以它开头, 结束时按它清掉 (只清自己建的)。
func socialTag(t *testing.T, db *gorm.DB) string {
	t.Helper()
	tag := fmt.Sprintf("soc%d", time.Now().UnixNano())
	t.Cleanup(func() {
		db.Exec("DELETE FROM identities WHERE subject LIKE ?", tag+"%")
		db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%")
	})
	return tag
}

// 身份内核对账号存储的契约: 写回编号、撞身份与撞稳定键分得开、并发只成一个、上游编号按字节比较、查不到返回空。
func TestSocialAccountStore_满足内核的契约(t *testing.T) {
	db := openTestDB(t)
	accounttest.Run(t, func(t *testing.T) accounttest.Env {
		return accounttest.Env{Store: NewSocialAccountStore(db), Tag: socialTag(t, db)}
	})
}

// 编号是空串、或不像自己的编号: 当「没有这个人」, 不报错 —— 报错会让「查无此人」变成「服务出错」。
func TestSocialAccountStore_认不出的编号当作没有这个人(t *testing.T) {
	store := NewSocialAccountStore(openTestDB(t))
	for _, id := range []account.UserID{"", " ", "0", "not-a-uuid", account.UserID(binuuid.Nil.String()), account.UserID(binuuid.MustNew().String())} {
		if u, err := store.GetUserByID(context.Background(), id); u != nil || err != nil {
			t.Errorf("编号 %q: (%v, %v), 期望 (nil, nil)", id, u, err)
		}
	}
}

// 「查失败」不能当成「没有」: 当成没有的话, 数据库抖一下, 老用户就被当成新人。认不出的编号也一样要真的查一次。
func TestSocialAccountStore_查失败返回错误(t *testing.T) {
	store := NewSocialAccountStore(openTestDB(t))
	broken, cancel := context.WithCancel(context.Background())
	cancel()
	for _, id := range []account.UserID{"", "not-a-uuid", account.UserID(binuuid.MustNew().String())} {
		if _, err := store.GetUserByID(broken, id); err == nil {
			t.Errorf("编号 %q: 库查不了却没有报错", id)
		}
	}
	if _, err := store.GetIdentity(broken, "google", "nobody"); err == nil {
		t.Error("按上游身份找人: 库查不了却没有报错")
	}
	if _, err := store.ExistsUsername(broken, "nobody"); err == nil {
		t.Error("用户名占用: 库查不了却没有报错")
	}
}

// insertAccount 直接插一行用户 (绕开被测的存储), 用来造本地账号、软删、停用这些情况。
func insertAccount(t *testing.T, db *gorm.DB, u model.User) model.User {
	t.Helper()
	if u.ID.IsZero() {
		u.ID = binuuid.MustNew()
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("建测试账号: %v", err)
	}
	return u
}

// 只看得见第三方账号; 起用户名时例外: 会撞唯一约束的行都要算上, 包括本地账号与软删的。
func TestSocialAccountStore_只看第三方账号_用户名例外(t *testing.T) {
	db := openTestDB(t)
	store, tag, ctx := NewSocialAccountStore(db), socialTag(t, db), context.Background()
	deletedAt, hash := time.Now(), "x"
	local := insertAccount(t, db, model.User{Username: tag + "-local", Kind: model.KindLocal, Status: model.StatusActive, PasswordHash: &hash})
	deleted := insertAccount(t, db, model.User{Username: tag + "-deleted", Kind: model.KindThirdParty, Status: model.StatusActive, DeletedAt: &deletedAt})

	if u, err := store.GetUserByID(ctx, account.UserID(local.ID.String())); u != nil || err != nil {
		t.Errorf("本地账号: (%v, %v), 期望 (nil, nil)", u, err)
	}
	if err := store.UpdateProfile(ctx, account.UserID(local.ID.String()), account.Profile{Name: "被改了"}); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.Raw("SELECT COALESCE(display_name, '') FROM users WHERE id = ?", local.ID).Scan(&name).Error; err != nil || name != "" {
		t.Errorf("本地账号的名字变成了 %q (%v): 第三方登录不能改本地账号", name, err)
	}
	for _, username := range []string{local.Username, deleted.Username} {
		if taken, err := store.ExistsUsername(ctx, username); err != nil || !taken {
			t.Errorf("用户名 %q: (%v, %v), 期望已占用", username, taken, err)
		}
	}
}

// 停用、软删的都不能登录。
func TestSocialAccountStore_停用与软删不能登录(t *testing.T) {
	db := openTestDB(t)
	store, tag := NewSocialAccountStore(db), socialTag(t, db)
	deletedAt := time.Now()
	for label, tc := range map[string]struct {
		status    model.Status
		deletedAt *time.Time
		enabled   bool
	}{
		"正常":  {model.StatusActive, nil, true},
		"封禁":  {model.StatusBanned, nil, false},
		"未激活": {model.StatusInactive, nil, false},
		"软删":  {model.StatusActive, &deletedAt, false},
	} {
		row := insertAccount(t, db, model.User{Username: fmt.Sprintf("%s-%d-%v", tag, tc.status, tc.deletedAt != nil),
			Kind: model.KindThirdParty, Status: tc.status, DeletedAt: tc.deletedAt})
		u, err := store.GetUserByID(context.Background(), account.UserID(row.ID.String()))
		if err != nil || u == nil || u.Enabled != tc.enabled {
			t.Errorf("%s: (%v, %v), 期望 Enabled=%v", label, u, err, tc.enabled)
		}
	}
}

// 稳定键没有时存 NULL: 存成空串的话, 第二个没有稳定键的账号就撞唯一约束。
func TestSocialAccountStore_没有稳定键时存NULL(t *testing.T) {
	db := openTestDB(t)
	store, tag, ctx := NewSocialAccountStore(db), socialTag(t, db), context.Background()
	for _, label := range []string{"a", "b"} {
		u := &account.User{Username: tag + label, Enabled: true}
		if err := store.CreateUserWithIdentity(ctx, u, &account.FederatedIdentity{Provider: "google", Subject: tag + label}); err != nil {
			t.Fatalf("第 %s 个没有稳定键的账号: %v", label, err)
		}
		var isNull bool
		if err := db.Raw("SELECT internal_id IS NULL FROM users WHERE username = ?", u.Username).Scan(&isNull).Error; err != nil || !isNull {
			t.Errorf("internal_id 不是 NULL (%v)", err)
		}
	}
}
