package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// 续期的编排测试: 真 SessionGuard + 与生产同一个账号状态查询 (NewAccountStatusFunc),
// 每条都在两种会话存储上跑 —— 内存实现, 与 TiDB 上的生产实现 (有测试库时; CI 必跑)。
//
// ⭐ 守的是一条顺序: 会失败的读库与签发都在轮换 (写库) 之前。
// 违反时的症状: 一次故障回 5xx 时旧 refresh 已被换走, 客户端照约定拿它重试 → 被判成重放 → 全部会话被吊销。

// refreshUsers 是可切换的用户仓储: 只实现 GetByID; failReads > 0 时接下来几次读返回故障。
type refreshUsers struct {
	repository.UserRepository
	mu        sync.Mutex
	user      model.User
	failReads int
}

func (r *refreshUsers) GetByID(_ context.Context, id binuuid.ID) (*model.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failReads > 0 {
		r.failReads--
		return nil, errors.New("注入的读库故障")
	}
	if id != r.user.ID {
		return nil, repository.ErrUserNotFound
	}
	u := r.user
	return &u, nil
}

func (r *refreshUsers) update(f func(u *model.User)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f(&r.user)
}

func (r *refreshUsers) failNextReads(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failReads = n
}

// refreshStore 造一个会话存储; uid 是本次测试用户, TiDB 实现据此在结束时清掉自己的行。
type refreshStore struct {
	name string
	open func(t *testing.T, uid binuuid.ID) localauth.SessionStore
}

var refreshStores = []refreshStore{
	{"内存", func(*testing.T, binuuid.ID) localauth.SessionStore { return localauth.NewSessionMemStore() }},
	{"TiDB", func(t *testing.T, uid binuuid.ID) localauth.SessionStore {
		db := testdb.Open(t) // 没有测试库时跳过 (CI 里不许跳过)
		t.Cleanup(func() { db.Exec("DELETE FROM user_sessions WHERE user_id = ?", uid) })
		return repository.NewSessionStore(db)
	}},
}

// forEachRefreshStore 在每种会话存储上各跑一遍 body。
func forEachRefreshStore(t *testing.T, body func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore)) {
	for _, s := range refreshStores {
		t.Run(s.name, func(t *testing.T) { body(t, s.open) })
	}
}

type refreshEnv struct {
	svc   *authService
	guard *localauth.SessionGuard
	store localauth.SessionStore
	users *refreshUsers
	auth  *flakyAuth
	uid   string

	mu     sync.Mutex
	events []localauth.EventKind
}

func newRefreshEnv(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore, auth *flakyAuth) *refreshEnv {
	t.Helper()
	signRetryDelays = []time.Duration{time.Millisecond, time.Millisecond} // 测试不等真实退避
	t.Cleanup(func() { signRetryDelays = []time.Duration{100 * time.Millisecond, 300 * time.Millisecond} })

	uid := binuuid.MustNew()
	env := &refreshEnv{
		users: &refreshUsers{user: model.User{ID: uid, Username: "tester", Status: model.StatusActive}},
		auth:  auth,
		uid:   uid.String(),
		store: open(t, uid),
	}
	guard, err := localauth.NewSessionGuard(env.store, NewAccountStatusFunc(env.users), 24*time.Hour,
		localauth.WithSessionAudit(func(_ context.Context, e localauth.AuditEvent) {
			env.mu.Lock()
			env.events = append(env.events, e.Kind)
			env.mu.Unlock()
		}))
	if err != nil {
		t.Fatal(err)
	}
	env.guard = guard
	tokens := newTestTokens(t, auth, nil)
	env.svc = &authService{
		tokens:        tokens,
		devices:       testDevices(t, guard, env.users, tokens),
		userRepo:      env.users,
		sessions:      guard,
		sessionLookup: env.store,
	}
	return env
}

func (e *refreshEnv) issue(t *testing.T) string {
	t.Helper()
	tok, _, err := e.guard.Issue(context.Background(), localauth.SessionRecord{UserID: e.uid})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// live 是该用户当前有效的会话数。
func (e *refreshEnv) live(t *testing.T) int {
	t.Helper()
	list, err := e.guard.List(context.Background(), e.uid)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func (e *refreshEnv) saw(kind localauth.EventKind) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, k := range e.events {
		if k == kind {
			return true
		}
	}
	return false
}

// internalFailure 断言是内部错误 (对外 500): 有错, 且 ⛔ 不是令牌问题 (401)。
func internalFailure(t *testing.T, res *RefreshResult, err error) {
	t.Helper()
	if err == nil || errors.Is(err, ErrInvalidRefreshToken) || errors.Is(err, ErrUserBanned) {
		t.Fatalf("应为内部错误, 实际 res=%+v err=%v", res, err)
	}
	if res != nil {
		t.Fatalf("内部错误时不该交出任何凭证, 实际 %+v", res)
	}
}

// ⭐ 签发一直失败 ⇒ 500, 且旧 refresh 原样有效: 恢复后拿它重试照常续期 (没被判成重放、没吊销全部)。
func Test续期_签发失败不动旧refresh(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		auth := &flakyAuth{failures: int32(len(signRetryDelays) + 1)} // 第一次续期的全部尝试都失败
		env := newRefreshEnv(t, open, auth)
		tok := env.issue(t)
		ctx := context.Background()

		res, err := env.svc.Refresh(ctx, tok, "")
		internalFailure(t, res, err)
		if n := env.live(t); n != 1 {
			t.Fatalf("签发失败后应仍有 1 条有效会话, 实际 %d", n)
		}

		res, err = env.svc.Refresh(ctx, tok, "")
		if err != nil {
			t.Fatalf("⛔ auth 恢复后拿旧 refresh 重试失败: %v —— 说明失败那次已经把它换走了", err)
		}
		if res.RefreshToken == "" || res.RefreshToken == tok || res.AccessToken != "access" {
			t.Fatalf("续期结果不对: %+v", res)
		}
		if env.saw(localauth.EventSessionReplayDetected) {
			t.Fatal("⛔ 重试被判成了重放")
		}
	})
}

// ⭐ 读用户的库故障 ⇒ 500, 且旧 refresh 原样有效。
func Test续期_读用户失败不动旧refresh(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{})
		tok := env.issue(t)
		ctx := context.Background()
		env.users.failNextReads(1)

		res, err := env.svc.Refresh(ctx, tok, "")
		internalFailure(t, res, err)
		if n := env.live(t); n != 1 {
			t.Fatalf("读库失败后应仍有 1 条有效会话, 实际 %d", n)
		}
		if _, err := env.svc.Refresh(ctx, tok, ""); err != nil {
			t.Fatalf("⛔ 库恢复后拿旧 refresh 重试失败: %v", err)
		}
		if env.saw(localauth.EventSessionReplayDetected) {
			t.Fatal("⛔ 重试被判成了重放")
		}
	})
}

// 正常续期: 新 refresh 能继续续期; 上一个 refresh 再来 = 重放 ⇒ 401 且吊销该用户全部会话 (含别的设备)。
// (⚠️ 重放按「上一个」哈希认: 隔了两次轮换的更早 token 查无来历, 只拒绝不吊销 —— localauth 的设计。)
func Test续期_新refresh可续_旧的重放吊销全部(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{})
		tok := env.issue(t)
		env.issue(t) // 另一台设备
		ctx := context.Background()

		r1, err := env.svc.Refresh(ctx, tok, "")
		if err != nil {
			t.Fatal(err)
		}
		r2, err := env.svc.Refresh(ctx, r1.RefreshToken, "")
		if err != nil {
			t.Fatalf("新 refresh 应能继续续期: %v", err)
		}
		if r2.RefreshToken == r1.RefreshToken {
			t.Fatal("每次续期都应换出新的 refresh")
		}
		if _, err := env.svc.Refresh(ctx, r1.RefreshToken, ""); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("用过的上一个 refresh 应 401, 实际 %v", err)
		}
		if !env.saw(localauth.EventSessionReplayDetected) {
			t.Fatal("上一个 refresh 再来应记重放")
		}
		if n := env.live(t); n != 0 {
			t.Fatalf("重放后应吊销该用户全部会话, 还剩 %d 条", n)
		}
		if _, err := env.svc.Refresh(ctx, r2.RefreshToken, ""); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("重放吊销之后新 refresh 也应 401, 实际 %v", err)
		}
	})
}

// 已登出的会话来续期 ⇒ 401, ⛔ 不吊销该用户的其它会话 (那不是重放)。
func Test续期_已登出的会话401且不吊销其它(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{})
		tok := env.issue(t)
		env.issue(t)
		ctx := context.Background()
		if err := env.guard.Logout(ctx, tok); err != nil {
			t.Fatal(err)
		}
		if _, err := env.svc.Refresh(ctx, tok, ""); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("已登出的会话应 401, 实际 %v", err)
		}
		if n := env.live(t); n != 1 {
			t.Fatalf("另一台设备的会话应保留, 实际剩 %d 条", n)
		}
		if env.saw(localauth.EventSessionReplayDetected) {
			t.Fatal("⛔ 已登出不是重放")
		}
	})
}

// 被封账号 ⇒ 401 且这条会话被吊销 —— auth 不可用时也一样 (不因签发失败变成 500)。
func Test续期_被封账号401并吊销该会话(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{failures: 1 << 20})
		tok := env.issue(t)
		env.users.update(func(u *model.User) { u.Status = model.StatusBanned })

		if _, err := env.svc.Refresh(context.Background(), tok, ""); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("被封账号续期应 401, 实际 %v", err)
		}
		if !env.saw(localauth.EventSessionAccountInactive) {
			t.Fatal("应记账号不可用事件")
		}
		if n := env.live(t); n != 0 {
			t.Fatalf("被封账号的会话应被吊销, 还剩 %d 条", n)
		}
	})
}

// 改密之前建的会话 ⇒ 401。
func Test续期_改密前的会话401(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{})
		tok := env.issue(t)
		changed := time.Now().Add(2 * time.Second) // 留出库里 datetime 取整的余量
		env.users.update(func(u *model.User) { u.PasswordChangedAt = &changed })

		if _, err := env.svc.Refresh(context.Background(), tok, ""); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("改密前的会话续期应 401, 实际 %v", err)
		}
		if !env.saw(localauth.EventSessionPasswordChanged) {
			t.Fatal("应记改密吊销事件")
		}
		if n := env.live(t); n != 0 {
			t.Fatalf("改密前的会话应被吊销, 还剩 %d 条", n)
		}
	})
}

// 并发拿同一个 refresh 续期: 只能成功一次 (轮换的原子性没有因为预查而丢)。
func Test续期_并发同一refresh只成功一次(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{})
		tok := env.issue(t)

		const n = 8
		var wg sync.WaitGroup
		errs := make([]error, n)
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				_, errs[i] = env.svc.Refresh(context.Background(), tok, "")
			}(i)
		}
		close(start)
		wg.Wait()

		ok := 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case !errors.Is(err, ErrInvalidRefreshToken):
				t.Errorf("并发中的失败应是 401, 实际 %v", err)
			}
		}
		if ok != 1 {
			t.Fatalf("⛔ 并发 %d 次续期成功了 %d 次 —— 轮换不再是原子的", n, ok)
		}
	})
}

// skewedLookup 让预查返回另一条会话 id —— 模拟预查与轮换对不上 (契约上不该发生)。
type skewedLookup struct{ SessionLookup }

func (l skewedLookup) FindByHash(ctx context.Context, hash []byte) (localauth.SessionRecord, bool, error) {
	rec, found, err := l.SessionLookup.FindByHash(ctx, hash)
	rec.ID += "0"
	return rec, found, err
}

// 预查与轮换结果对不上 ⇒ 内部错误, ⛔ 不交出预先签好的凭证, 且轮换出的会话被吊销 (没人持有它)。
func Test续期_预查与轮换对不上不交出凭证(t *testing.T) {
	forEachRefreshStore(t, func(t *testing.T, open func(*testing.T, binuuid.ID) localauth.SessionStore) {
		env := newRefreshEnv(t, open, &flakyAuth{})
		tok := env.issue(t)
		env.svc.sessionLookup = skewedLookup{env.store}

		res, err := env.svc.Refresh(context.Background(), tok, "")
		internalFailure(t, res, err)
		if n := env.live(t); n != 0 {
			t.Fatalf("轮换出的会话没人持有, 应被吊销, 还剩 %d 条", n)
		}
	})
}

// 重用宽限接到续期上: 回答丢了、拿刚换下的那一把再来, 预查与轮换都要认它 —— 只有一边认的话, 会落到
// 「预查与轮换对不上」而回 500, 并把刚轮换出的会话吊销掉。
func Test续期_回答丢了拿旧令牌再来(t *testing.T) {
	env := newRefreshEnv(t, func(t *testing.T, uid binuuid.ID) localauth.SessionStore {
		db := testdb.Open(t)
		t.Cleanup(func() { db.Exec("DELETE FROM user_sessions WHERE user_id = ?", uid) })
		return repository.NewSessionStore(db, repository.WithReuseGrace(time.Minute))
	}, &flakyAuth{})
	ctx := context.Background()
	phone, other := env.issue(t), env.issue(t)

	if _, err := env.svc.Refresh(ctx, phone, ""); err != nil { // 这个回答客户端没收到
		t.Fatal(err)
	}
	got, err := env.svc.Refresh(ctx, phone, "")
	if err != nil {
		t.Fatalf("⛔ 宽限内再来应能续上, 实际 %v", err)
	}
	if got.AccessToken == "" || got.RefreshToken == "" || got.RefreshToken == phone {
		t.Fatalf("应发新的一对令牌: %+v", got)
	}
	if n := env.live(t); n != 2 {
		t.Fatalf("⛔ 两条会话都应还在, 实际 %d", n)
	}
	for _, tok := range []string{got.RefreshToken, other} {
		if _, err := env.svc.Refresh(ctx, tok, ""); err != nil {
			t.Fatalf("之后应照常能续: %v", err)
		}
	}
	for _, e := range env.events {
		if e == localauth.EventSessionReplayDetected {
			t.Fatal("⛔ 被判成了重放")
		}
	}
}
