package service

import (
	"context"
	"testing"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// ⭐ 改昵称只改昵称: email 有唯一约束且只豁免 NULL —— 没有邮箱的账号 (第三方登录建的都是) 改昵称时
// 若把 email 一起写成空串, 第一个人的邮箱从 NULL 变成空串, 第二个人撞唯一键。
func Test改昵称_没有邮箱的账号互不影响(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	repo := repository.NewUserRepository(db)
	svc := &userService{userRepo: repo}

	newUser := func(email *string) *model.User {
		id := binuuid.MustNew()
		u := &model.User{Kind: model.KindLocal, ID: id, Username: "nick_" + id.String(), DisplayName: "原昵称", Email: email, Status: model.StatusActive}
		if err := repo.Insert(ctx, u); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Exec("DELETE FROM users WHERE id = ?", id) })
		return u
	}
	rename := func(u *model.User, sentEmail string) *model.User {
		t.Helper()
		if _, err := svc.Update(ctx, u.ID, "新昵称", sentEmail); err != nil {
			t.Errorf("改昵称应成功, 实际 %v", err)
		}
		got, err := repo.GetByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	for _, u := range []*model.User{newUser(nil), newUser(nil)} {
		if got := rename(u, ""); got.DisplayName != "新昵称" || got.Email != nil {
			t.Errorf("昵称应已改、email 应仍是 NULL, 实际 %q %v", got.DisplayName, got.Email)
		}
	}
	// 对照: 有邮箱的账号改昵称, 邮箱原样留着
	mail := binuuid.MustNew().String() + "@example.invalid"
	if got := rename(newUser(&mail), mail); got.DisplayName != "新昵称" || got.Email == nil || *got.Email != mail {
		t.Errorf("昵称应已改、email 应不变, 实际 %q %v", got.DisplayName, got.Email)
	}
}
