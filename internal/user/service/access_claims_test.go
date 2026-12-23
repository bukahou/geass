package service

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

func TestAccessClaimsFor(t *testing.T) {
	user := &model.User{ID: binuuid.MustNew(), Username: "tester"}
	want := &authv1.AccessClaims{UserId: user.ID.String(), Username: "tester", SessionId: "42"}
	if got := AccessClaimsFor(user, "42"); !proto.Equal(got, want) {
		t.Errorf("应是 %v, 实际 %v", want, got)
	}
	if got := AccessClaimsFor(&model.User{Username: "x"}, "42").GetUserId(); got != "" {
		t.Errorf("全零的用户 id 应留空 (签发时被拒), 实际 %q", got)
	}
}

// loginUsers / nopLogins 补上登录收尾用到的两处写入。
type loginUsers struct{ *refreshUsers }

func (loginUsers) UpdateLastLogin(context.Context, binuuid.ID) error { return nil }

type nopLogins struct{ repository.LoginRepository }

func (nopLogins) Insert(context.Context, *model.LoginRecord) error { return nil }

// 登录与续期签的是同一份内容, 会话 id 就是刚建的那条会话。
func Test登录与续期签的内容相同(t *testing.T) {
	auth := &flakyAuth{}
	env := newRefreshEnv(t, refreshStores[0].open, auth)
	env.svc.userRepo, env.svc.loginRepo, env.svc.permRepo = loginUsers{env.users}, nopLogins{}, nopPermRepo{}
	ctx := context.Background()

	user := env.users.user
	res, err := env.svc.issueSession(ctx, &user, LoginInput{})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := env.guard.List(ctx, env.uid)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("应有一条会话: %v %v", sessions, err)
	}
	want := &authv1.AccessClaims{UserId: env.uid, Username: "tester", SessionId: sessions[0].ID}
	if want.SessionId == "" {
		t.Fatal("会话 id 不该是空的")
	}
	if got := auth.claims.Swap(nil); !proto.Equal(got, want) {
		t.Errorf("登录: 应签 %v, 实际 %v", want, got)
	}
	if _, err := env.svc.Refresh(ctx, res.RefreshToken, ""); err != nil {
		t.Fatal(err)
	}
	if got := auth.claims.Load(); !proto.Equal(got, want) {
		t.Errorf("续期: 应签 %v, 实际 %v", want, got)
	}
}
