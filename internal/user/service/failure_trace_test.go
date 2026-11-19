package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

type warnRecorder struct {
	mu   sync.Mutex
	msgs []string
}

func (r *warnRecorder) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (r *warnRecorder) Handle(_ context.Context, rec slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, rec.Message)
	return nil
}
func (r *warnRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *warnRecorder) WithGroup(string) slog.Handler      { return r }

func recordWarnings(t *testing.T) *warnRecorder {
	t.Helper()
	rec := &warnRecorder{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return rec
}

type adminPerms struct {
	repository.PermissionRepository
}

func (adminPerms) ListByUserID(context.Context, binuuid.ID) ([]string, error) {
	return []string{model.PermUserManage}, nil
}

type activeUsers struct{ repository.UserRepository }

func (activeUsers) GetByID(_ context.Context, id binuuid.ID) (*model.User, error) {
	return &model.User{ID: id, Status: model.StatusActive}, nil
}
func (activeUsers) UpdateStatus(context.Context, binuuid.ID, model.Status) error { return nil }

type failingRevoke struct {
	repository.SessionRepository
	err error
}

func (f failingRevoke) RevokeAllByUserID(context.Context, binuuid.ID) error { return f.err }

// 封禁时吊销已有会话失败: 封禁本身照常成功 (状态已改, refresh 时也会拦), 但必须留下 WARN。
// 阳性对照: 吊销成功时不记 WARN。
func Test封禁_吊销会话失败要留痕(t *testing.T) {
	rec := recordWarnings(t)
	caller, _ := binuuid.New()
	target, _ := binuuid.New()

	s := &userService{permRepo: adminPerms{}, userRepo: activeUsers{}, sessionRepo: failingRevoke{err: errors.New("db 挂了")}}
	if err := s.BanUser(context.Background(), caller, target, "banned"); err != nil {
		t.Fatalf("吊销失败不该让封禁失败: %v", err)
	}
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "吊销") {
		t.Fatalf("应记一条吊销失败的 WARN, 实际 %v", rec.msgs)
	}

	rec.msgs = nil
	s.sessionRepo = failingRevoke{}
	if err := s.BanUser(context.Background(), caller, target, "banned"); err != nil {
		t.Fatal(err)
	}
	if len(rec.msgs) != 0 {
		t.Fatalf("吊销成功时不该记 WARN, 实际 %v", rec.msgs)
	}
}
