package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/gokit/localauth"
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

// failingRevoke 会话吊销一律失败的存储。
type failingRevoke struct{ localauth.SessionStore }

func (failingRevoke) RevokeAllByUser(context.Context, string) (int, error) {
	return 0, errors.New("db 挂了")
}

// 封禁时吊销已有会话失败: 封禁本身照常成功 (状态已改, 续期时也会拦), 但必须留下 WARN。
// 阳性对照: 吊销成功时不记 WARN。
func Test封禁_吊销会话失败要留痕(t *testing.T) {
	f, ctx := newAccountFixture(t, nil), context.Background()
	admin, one, two := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive), f.user("two", model.StatusActive)
	rec := recordWarnings(t)
	if err := f.svc.SetStatus(ctx, admin, one, "banned"); err != nil {
		t.Fatal(err)
	}
	if len(rec.msgs) != 0 {
		t.Fatalf("吊销成功时不该记 WARN, 实际 %v", rec.msgs)
	}
	broken, err := localauth.NewSessionGuard(failingRevoke{repository.NewSessionStore(f.db)}, NewAccountStatusFunc(f.svc.cfg.Users), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.cfg.Sessions = broken
	if err := f.svc.SetStatus(ctx, admin, two, "banned"); err != nil {
		t.Fatalf("吊销失败不该让封禁失败: %v", err)
	}
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "吊销") {
		t.Fatalf("应记一条吊销失败的 WARN, 实际 %v", rec.msgs)
	}
}

type eventRecorder struct {
	mu     sync.Mutex
	events []string
}

func (r *eventRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *eventRecorder) Handle(_ context.Context, rec slog.Record) error {
	rec.Attrs(func(a slog.Attr) bool {
		if a.Key == "event" {
			r.mu.Lock()
			r.events = append(r.events, a.Value.String())
			r.mu.Unlock()
		}
		return true
	})
	return nil
}
func (r *eventRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *eventRecorder) WithGroup(string) slog.Handler      { return r }

// 修改用户状态要留审计事件 (谁把谁从什么状态改成什么)。
func Test封禁_留审计事件(t *testing.T) {
	f := newAccountFixture(t, nil)
	admin, user := f.user("boss", model.StatusActive, managePerm), f.user("one", model.StatusActive)
	rec := &eventRecorder{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })
	if err := f.svc.SetStatus(context.Background(), admin, user, "banned"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range rec.events {
		found = found || e == "user.status_changed"
	}
	if !found {
		t.Fatalf("应有 user.status_changed 审计事件, 实际 %v", rec.events)
	}
}
