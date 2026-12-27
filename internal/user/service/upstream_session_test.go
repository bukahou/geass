package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// oneUserByID 只有一个用户的库; 建会话、签令牌都不该走到, 走到就是空指针。
type oneUserByID struct {
	repository.UserRepository
	user model.User
}

func (r oneUserByID) GetByID(_ context.Context, id binuuid.ID) (*model.User, error) {
	if id != r.user.ID {
		return nil, repository.ErrUserNotFound
	}
	u := r.user
	return &u, nil
}

// 内核核对完到建会话之间账号恰好被停用、删掉: 不给会话, 并且与「出错」分得开。
func TestStartUpstreamSession_中途不能登录的不给会话(t *testing.T) {
	deletedAt := time.Now()
	id := binuuid.MustNew()
	start := func(user model.User, userID string) (*LoginResult, error) {
		users := oneUserByID{user: user}
		guard, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(), NewAccountStatusFunc(users), time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		devices := testDevices(t, guard, users, newTestTokens(t, stubAuthClient{}, nil))
		svc := &authService{signIns: testSignIns(t, devices, users, nopPermRepo{}, NewLoginRecorder(nopLoginRepo{}, users))}
		return svc.StartUpstreamSession(context.Background(), UpstreamSessionInput{UserID: userID, Upstream: "google"})
	}
	for label, u := range map[string]model.User{
		"停用": {ID: id, Status: model.StatusBanned},
		"软删": {ID: id, Status: model.StatusActive, DeletedAt: &deletedAt},
	} {
		if out, err := start(u, id.String()); out != nil || !errors.Is(err, ErrUserBanned) {
			t.Errorf("%s: (%v, %v), 期望 ErrUserBanned", label, out, err)
		}
	}
	for _, malformed := range []string{"", "not-a-uuid"} {
		if out, err := start(model.User{ID: id, Status: model.StatusActive}, malformed); out != nil || err == nil || errors.Is(err, ErrUserBanned) {
			t.Errorf("编号 %q: (%v, %v), 期望报错且不是「已停用」", malformed, out, err)
		}
	}
}
