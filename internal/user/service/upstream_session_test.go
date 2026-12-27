package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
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
	for label, u := range map[string]model.User{
		"停用": {ID: id, Status: model.StatusBanned},
		"软删": {ID: id, Status: model.StatusActive, DeletedAt: &deletedAt},
	} {
		svc := &authService{userRepo: oneUserByID{user: u}}
		if out, err := svc.StartUpstreamSession(context.Background(), UpstreamSessionInput{UserID: id.String()}); out != nil || !errors.Is(err, ErrUserBanned) {
			t.Errorf("%s: (%v, %v), 期望 ErrUserBanned", label, out, err)
		}
	}
	svc := &authService{userRepo: oneUserByID{user: model.User{ID: id, Status: model.StatusActive}}}
	for _, unknown := range []string{"", "not-a-uuid", binuuid.MustNew().String()} {
		if out, err := svc.StartUpstreamSession(context.Background(), UpstreamSessionInput{UserID: unknown}); out != nil || err == nil || errors.Is(err, ErrUserBanned) {
			t.Errorf("编号 %q: (%v, %v), 期望报错且不是「已停用」", unknown, out, err)
		}
	}
}
