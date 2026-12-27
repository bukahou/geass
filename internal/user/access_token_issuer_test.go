package user

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/binuuid"
)

type oneUser struct {
	repository.UserRepository
	user model.User
}

func (o oneUser) GetByID(context.Context, binuuid.ID) (*model.User, error) { return &o.user, nil }

type captureAuth struct {
	claims *authv1.AccessClaims
	ttl    time.Duration
}

func (c *captureAuth) Sign(_ context.Context, in client.SignInput) (*client.SignResult, error) {
	c.claims, c.ttl = in.Claims, in.TTL
	return &client.SignResult{Token: "t"}, nil
}

// 改密 / 改邮箱后给当前设备重签的内容: 用户、登录名、会话一项不少 (少了会话 id, 「登出其它设备」就用不了)。
func TestMakeAccessTokenIssuer_内容齐全(t *testing.T) {
	user := model.User{ID: binuuid.MustNew(), Username: "tester"}
	auth := &captureAuth{}
	tokens, err := service.NewAccessTokens(auth, nil, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := makeAccessTokenIssuer(tokens, oneUser{user: user})(context.Background(), user.ID.String(), "42"); err != nil {
		t.Fatal(err)
	}
	want := &authv1.AccessClaims{UserId: user.ID.String(), Username: "tester", SessionId: "42"}
	if !proto.Equal(auth.claims, want) {
		t.Errorf("应签 %v, 实际 %v", want, auth.claims)
	}
	if auth.ttl != 15*time.Minute {
		t.Errorf("有效期应照给的用, 实际 %v", auth.ttl)
	}
}
