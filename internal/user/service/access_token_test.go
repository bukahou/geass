package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// newTestTokens 装一个签令牌的; epochs 为 nil = 没启用吊销纪元。
func newTestTokens(t *testing.T, auth client.AuthClient, epochs RevocationEpochs) *AccessTokens {
	t.Helper()
	tokens, err := NewAccessTokens(auth, epochs, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

// recordingSigner 记下每次要签的内容; onSign 在签之前跑。
type recordingSigner struct {
	mu     sync.Mutex
	signed []client.SignInput
}

func (r *recordingSigner) Sign(_ context.Context, in client.SignInput) (*client.SignResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signed = append(r.signed, in)
	return &client.SignResult{Token: "access", ExpiresAt: time.Now().Add(in.TTL)}, nil
}

func (r *recordingSigner) last(t *testing.T) client.SignInput {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.signed) == 0 {
		t.Fatal("一张都没签")
	}
	return r.signed[len(r.signed)-1]
}

// epochsAt 一份固定的吊销纪元; 键是用户编号或空串 (全站)。err 非空时读不到。
type epochsAt struct {
	at  map[string]time.Time
	err error
}

func (e epochsAt) LoadEpoch(_ context.Context, key string) (time.Time, bool, error) {
	if e.err != nil {
		return time.Time{}, false, e.err
	}
	at, ok := e.at[key]
	return at, ok, nil
}

func TestNewAccessTokens_缺有效期或客户端不予构造(t *testing.T) {
	for ttl, ok := range map[time.Duration]bool{0: false, -time.Second: false, time.Minute: true} {
		if _, err := NewAccessTokens(stubAuthClient{}, nil, ttl); (err == nil) != ok {
			t.Errorf("有效期 %v: 应能构造=%v, 实际 %v", ttl, ok, err)
		}
	}
	if _, err := NewAccessTokens(nil, nil, time.Minute); err == nil {
		t.Error("没有 auth 客户端也构造成功了")
	}
}

// 签发时刻取最晚的那一个: 现在往前放几秒 / 本人的纪元 / 全站纪元 / 调用方给的重签时刻。
func TestAccessTokens_签发时刻取最晚的(t *testing.T) {
	now := time.Date(2030, 1, 2, 12, 0, 0, 500_000_000, time.UTC)
	user := &model.User{ID: binuuid.MustNew(), Username: "tester", Status: model.StatusActive}
	usual := now.Add(-localaccount.ClockSkewAllowance)
	next := now.Truncate(time.Second).Add(time.Second) // 刚吊销过: 纪元推到了下一秒
	for name, tc := range map[string]struct {
		epochs    RevocationEpochs
		reissueAt time.Time
		want      time.Time
	}{
		"没启用吊销纪元":       {nil, time.Time{}, usual},
		"没有纪元":          {epochsAt{}, time.Time{}, usual},
		"很早以前的纪元":       {epochsAt{at: map[string]time.Time{user.ID.String(): now.Add(-time.Hour), siteWideEpochKey: now.Add(-time.Hour)}}, time.Time{}, usual},
		"本人刚被吊销过":       {epochsAt{at: map[string]time.Time{user.ID.String(): next}}, time.Time{}, next},
		"刚登出过所有人":       {epochsAt{at: map[string]time.Time{siteWideEpochKey: next}}, time.Time{}, next},
		"两个都有取较晚的":      {epochsAt{at: map[string]time.Time{user.ID.String(): next.Add(time.Second), siteWideEpochKey: next}}, time.Time{}, next.Add(time.Second)},
		"重签时刻更晚":        {epochsAt{at: map[string]time.Time{user.ID.String(): next}}, next.Add(time.Second), next.Add(time.Second)},
		"读不到纪元时靠重签时刻":   {epochsAt{err: errors.New("连不上")}, next, next},
		"读不到纪元又没有重签时刻的": {epochsAt{err: errors.New("连不上")}, time.Time{}, usual},
	} {
		signer := &recordingSigner{}
		tokens := newTestTokens(t, signer, tc.epochs)
		tokens.now = func() time.Time { return now }
		ctx := context.Background()
		if _, err := tokens.Sign(ctx, user, "42", tokens.LoadEpochs(ctx, user.ID), tc.reissueAt); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := signer.last(t); !got.IssuedAt.Equal(tc.want) || got.TTL != time.Hour || got.Claims.GetSessionId() != "42" || got.Claims.GetUserId() != user.ID.String() {
			t.Errorf("%s: 签发时刻 %v, 期望 %v (%+v)", name, got.IssuedAt, tc.want, got)
		}
	}
}

// 读不到纪元时照常签, 但要留痕; 编号是空的不去读 (空串是全站纪元的键)。
func TestAccessTokens_读不到纪元照常签并留痕(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	tokens := newTestTokens(t, &recordingSigner{}, epochsAt{err: errors.New("连不上")})
	tokens.LoadEpochs(context.Background(), binuuid.MustNew())
	if got := logs.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "event=session.revocation_check_unavailable") {
		t.Errorf("应留一条 WARN, 实际 %q", got)
	}

	asked := &askedKeys{}
	newTestTokens(t, &recordingSigner{}, asked).LoadEpochs(context.Background(), binuuid.ID{})
	if len(asked.keys) != 1 || asked.keys[0] != siteWideEpochKey {
		t.Errorf("没有编号时只该读全站的一次, 实际 %q", asked.keys)
	}
}

type askedKeys struct{ keys []string }

func (a *askedKeys) LoadEpoch(_ context.Context, key string) (time.Time, bool, error) {
	a.keys = append(a.keys, key)
	return time.Time{}, false, nil
}

// timeline 登录收尾的几步各发生在什么时候, 与「在某一步之后插一手」(模拟恰好在这时封禁)。
type timeline struct {
	mu     sync.Mutex
	steps  []string
	after  string
	inject func()
}

func (l *timeline) mark(step string) {
	l.mu.Lock()
	l.steps = append(l.steps, step)
	fire := l.after == step && l.inject != nil
	l.mu.Unlock()
	if fire {
		l.inject()
	}
}

type tracedEpochs struct {
	line *timeline
	at   *sync.Map
}

func (e tracedEpochs) LoadEpoch(_ context.Context, key string) (time.Time, bool, error) {
	at, ok := e.at.Load(key)
	if key == siteWideEpochKey {
		e.line.mark("读纪元")
	}
	if !ok {
		return time.Time{}, false, nil
	}
	return at.(time.Time), true, nil
}

type tracedSessions struct {
	localauth.SessionStore
	line *timeline
}

func (s tracedSessions) Create(ctx context.Context, rec localauth.SessionRecord, hash []byte) (localauth.SessionRecord, error) {
	out, err := s.SessionStore.Create(ctx, rec, hash)
	s.line.mark("写会话")
	return out, err
}

type tracedUsers struct {
	repository.UserRepository
	line *timeline
	user *sync.Map // "status" → model.Status
}

func (u tracedUsers) GetByID(_ context.Context, id binuuid.ID) (*model.User, error) {
	status, _ := u.user.Load("status")
	out := &model.User{ID: id, Username: "tester", Status: status.(model.Status)}
	u.line.mark("读账号")
	return out, nil
}
func (tracedUsers) UpdateLastLogin(context.Context, binuuid.ID) error { return nil }

type tracedSigner struct {
	recordingSigner
	line *timeline
}

func (s *tracedSigner) Sign(ctx context.Context, in client.SignInput) (*client.SignResult, error) {
	s.line.mark("签令牌")
	return s.recordingSigner.Sign(ctx, in)
}

// ⭐ 恰好在登录收尾的途中封禁 (按真的次序: 改状态 → 踢会话 → 推纪元), 不管落在哪两步之间, 都拿不到能用的令牌:
// 要么登录被拒、刚写的会话也收回了, 要么会话被踢掉、令牌早于封禁推出来的纪元。
func Test登录收尾_途中封禁拿不到能用的令牌(t *testing.T) {
	for _, after := range []string{"读纪元", "写会话", "读账号", "签令牌"} {
		t.Run("封在「"+after+"」之后", func(t *testing.T) {
			line, epochs, state := &timeline{after: after}, &sync.Map{}, &sync.Map{}
			state.Store("status", model.StatusActive)
			users := tracedUsers{line: line, user: state}
			store := localauth.NewSessionMemStore()
			guard, err := localauth.NewSessionGuard(tracedSessions{store, line}, NewAccountStatusFunc(users), time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			user := &model.User{ID: binuuid.MustNew(), Username: "tester", Status: model.StatusActive}
			signer := &tracedSigner{line: line}
			svc := &authService{
				tokens: newTestTokens(t, signer, tracedEpochs{line, epochs}), userRepo: users,
				sessions: guard, loginRepo: nopLoginRepo{}, permRepo: nopPermRepo{},
			}
			var bannedAt time.Time
			line.inject = func() {
				state.Store("status", model.StatusBanned)
				if _, err := guard.RevokeAll(context.Background(), user.ID.String()); err != nil {
					t.Error(err)
				}
				bannedAt = time.Now().Truncate(time.Second).Add(time.Second)
				epochs.Store(user.ID.String(), bannedAt)
			}

			res, err := svc.issueSession(context.Background(), user, LoginInput{})
			if bannedAt.IsZero() {
				t.Fatalf("没有走到「%s」, 实际经过 %v", after, line.steps)
			}
			live, _ := guard.List(context.Background(), user.ID.String())
			if len(live) != 0 {
				t.Errorf("封禁之后还留着 %d 条会话", len(live))
			}
			if err != nil {
				if !errors.Is(err, ErrUserBanned) || res != nil {
					t.Errorf("应说账号不可用且不交出任何东西, 实际 %+v %v", res, err)
				}
				return
			}
			if at := signer.last(t).IssuedAt; !at.Before(bannedAt) {
				t.Errorf("封禁之前签的令牌没有失效: 签发时刻 %v, 纪元 %v", at, bannedAt)
			}
		})
	}
}

// 签不出令牌时, 刚写的会话不留着 (没有人拿到过它)。
func Test登录收尾_签不出令牌就收回会话(t *testing.T) {
	signRetryDelays = []time.Duration{time.Millisecond}
	t.Cleanup(func() { signRetryDelays = []time.Duration{100 * time.Millisecond, 300 * time.Millisecond} })
	state := &sync.Map{}
	state.Store("status", model.StatusActive)
	users := tracedUsers{line: &timeline{}, user: state}
	guard, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(), NewAccountStatusFunc(users), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	user := &model.User{ID: binuuid.MustNew(), Status: model.StatusActive}
	svc := &authService{
		tokens: newTestTokens(t, &flakyAuth{failures: 99}, nil), userRepo: users,
		sessions: guard, loginRepo: nopLoginRepo{}, permRepo: nopPermRepo{},
	}
	if res, err := svc.issueSession(context.Background(), user, LoginInput{}); err == nil || errors.Is(err, ErrUserBanned) || res != nil {
		t.Fatalf("应是内部错误, 实际 %+v %v", res, err)
	}
	if live, _ := guard.List(context.Background(), user.ID.String()); len(live) != 0 {
		t.Errorf("还留着 %d 条没人持有的会话", len(live))
	}
}

// 刚被吊销过的人马上续期, 签出的令牌不能一出来就失效。
func Test续期_刚吊销过之后签的不早于纪元(t *testing.T) {
	signer := &recordingSigner{}
	env := newRefreshEnv(t, refreshStores[0].open, &flakyAuth{})
	epoch := time.Now().Truncate(time.Second).Add(time.Second)
	env.svc.tokens = newTestTokens(t, signer, epochsAt{at: map[string]time.Time{env.uid: epoch}})
	if _, err := env.svc.Refresh(context.Background(), env.issue(t), ""); err != nil {
		t.Fatal(err)
	}
	if at := signer.last(t).IssuedAt; at.Before(epoch) {
		t.Errorf("签发时刻 %v 早于纪元 %v, 一出来就失效", at, epoch)
	}
}
