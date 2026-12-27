package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

const knownPassword = "correct horse battery"

type localFixture struct {
	t      *testing.T
	db     *gorm.DB
	users  repository.UserRepository
	auth   AuthService
	svc    UserService
	kernel *localaccount.Accounts
	recent *RecentAuth
	mails  testMails
	tag    string
	// beforeSession 下一条会话写进库之前插进来做的事, 只做一次
	beforeSession func()
}

// sessionsWithGap 写会话之前先做 fixture 插进来的事: 造「内核交出结果之后、会话写进去之前」这一段里发生的事。
type sessionsWithGap struct {
	localauth.SessionStore
	f *localFixture
}

func (s sessionsWithGap) Create(ctx context.Context, rec localauth.SessionRecord, hash []byte) (localauth.SessionRecord, error) {
	if meanwhile := s.f.beforeSession; meanwhile != nil {
		s.f.beforeSession = nil
		meanwhile()
	}
	return s.SessionStore.Create(ctx, rec, hash)
}

func newLocalFixture(t *testing.T) *localFixture {
	return newLocalFixtureWith(t, nil, newTestTokens(t, stubAuthClient{}, nil))
}

func newLocalFixtureWith(t *testing.T, epochs localaccount.EpochStore, tokens *AccessTokens, clock ...func() time.Time) *localFixture {
	t.Helper()
	db := testdb.Open(t)
	f := &localFixture{t: t, db: db, tag: "svc" + strings.ReplaceAll(binuuid.MustNew().String(), "-", "")[20:]}
	users, sessions, perms := repository.NewUserRepository(db), sessionsWithGap{repository.NewSessionStore(db), f}, repository.NewPermissionRepository(db)
	guard, err := localauth.NewSessionGuard(sessions, NewAccountStatusFunc(users), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	kernel, _, mails := testKernel(t, db, epochs, clock...)
	devices := testDevices(t, guard, users, tokens)
	records := NewLoginRecorder(repository.NewLoginRepository(db), users)
	signIns, identities := testSignIns(t, devices, users, perms, records), repository.NewIdentityRepository(db)
	recent, err := NewRecentAuth(repository.NewSessionRepository(db), kernel.Policy())
	if err != nil {
		t.Fatal(err)
	}
	if len(clock) > 0 {
		recent.now = clock[0]
	}
	auth, err := NewAuthService(AuthServiceConfig{
		Local: kernel, Users: users, SignIns: signIns, Devices: devices, Tokens: tokens, Sessions: guard, SessionLookup: sessions,
		SessionRepo: repository.NewSessionRepository(db), Identities: identities, Admission: localaccount.AdmitAll(),
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewUserService(UserServiceConfig{
		Users: users, Permissions: perms, Sessions: guard, Recent: recent, SignIns: signIns, Local: kernel, Identities: identities,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.users, f.auth, f.svc, f.kernel, f.recent, f.mails = users, auth, svc, kernel, recent, mails
	t.Cleanup(func() {
		records.Wait(context.Background())
		like := f.tag + "%"
		for _, table := range []string{"user_sessions", "user_logins"} {
			db.Exec("DELETE FROM "+table+" WHERE user_id IN (SELECT id FROM users WHERE username LIKE ?)", like)
		}
		db.Exec("DELETE FROM users WHERE username LIKE ?", like)
		db.Exec("DELETE FROM idp_local_counters WHERE counter_key LIKE ?", like)
	})
	return f
}

func (f *localFixture) account(name string, change func(*model.User)) *model.User {
	f.t.Helper()
	raw, err := bcrypt.GenerateFromPassword([]byte(knownPassword), bcrypt.MinCost)
	if err != nil {
		f.t.Fatal(err)
	}
	hash, email := string(raw), f.tag+name+"@example.test"
	u := &model.User{ID: binuuid.MustNew(), Kind: model.KindLocal, Username: f.tag + name, Email: &email, EmailVerified: true, PasswordHash: &hash, Status: model.StatusActive}
	if change != nil {
		change(u)
	}
	if err := f.users.Insert(context.Background(), u); err != nil {
		f.t.Fatal(err)
	}
	return u
}

// 能登录的只有「正常」一种状态; 停用、封禁、库里出现了不认识的值, 都登不进来 (口令对了也一样)。
// ⭐ 走真的登录: 判据写成「不是封禁就能登」时, 停用只影响续期、不影响重新登录, 等于没停用。
func TestLogin_只有正常状态能登录(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	for name, status := range map[string]model.Status{"active": model.StatusActive, "inactive": model.StatusInactive, "banned": model.StatusBanned, "unknown": model.Status(99)} {
		u := f.account(name, func(u *model.User) { u.Status = status })
		out, err := f.auth.Login(ctx, LoginInput{Identifier: u.Username, Password: knownPassword})
		if status == model.StatusActive {
			if err != nil || out.User.ID != u.ID || out.AccessToken == "" || out.RefreshToken == "" {
				t.Errorf("正常的账号登不进来: %v", err)
			}
			continue
		}
		if localaccount.CodeOf(err) != localaccount.CodeAccountDisabled || out != nil {
			t.Errorf("%s: 应说账号已停用, 实际 %v %v", name, out, err)
		}
	}
}

// 改邮箱把吊销纪元推到了下一秒。给当前设备重签时恰好读不到纪元, 也要签在它之后 (靠内核交回的重签时刻), 否则一出来就失效。
func TestConfirmEmailChange_读不到纪元时当前设备照样能用(t *testing.T) {
	epochs, signer := &memEpochs{at: map[string]time.Time{}}, &recordingSigner{}
	f, ctx := newLocalFixtureWith(t, epochs, newTestTokens(t, signer, epochsAt{err: errStorageDown})), context.Background()
	u := f.account("owner", nil)
	session := f.signIn(u)
	if err := f.svc.RequestEmailChange(ctx, u.ID, session, f.tag+"next@example.test"); err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.ConfirmEmailChange(ctx, u.ID, session, f.mails.nextCode(t))
	if err != nil || out.Login == nil {
		t.Fatalf("改邮箱: %+v %v", out, err)
	}
	if at := signer.last(t).IssuedAt; len(epochs.at) == 0 || epochs.revoked(u.ID, at) {
		t.Errorf("签发时刻 %v 早于纪元 %v", at, epochs.at)
	}
}

// 资料接口不能改邮箱: 邮箱是找回口令的凭据, 拿到一张临时的访问令牌就能换掉它的话, 等于能永久接管账号。
func TestUpdate_不能改邮箱(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	u := f.account("owner", nil)
	if _, err := f.svc.Update(ctx, u.ID, "新昵称", "attacker@evil.invalid"); !errors.Is(err, ErrEmailChangeRequiresVerification) {
		t.Fatalf("应拒绝, 实际 %v", err)
	}
	if got, _ := f.users.GetByID(ctx, u.ID); got.EmailOrEmpty() != u.EmailOrEmpty() || !got.EmailVerified || got.DisplayName == "新昵称" {
		t.Fatalf("拒绝了但库里变了: %+v", got)
	}
	if got, err := f.svc.Update(ctx, u.ID, "新昵称", u.EmailOrEmpty()); err != nil || got.DisplayName != "新昵称" {
		t.Fatalf("邮箱没变时应能改昵称: %v", err)
	}
}

// 登不了的账号不给会话, 已经写下的也收回; 刚被删掉与停用对本人是一回事。
func TestDeviceSessions_账号不能用(t *testing.T) {
	gone := time.Now()
	id := binuuid.MustNew()
	for name, users := range map[string]repository.UserRepository{
		"停用": oneUserByID{user: model.User{ID: id, Status: model.StatusBanned}},
		"软删": oneUserByID{user: model.User{ID: id, Status: model.StatusActive, DeletedAt: &gone}},
		"没了": missingUsers{err: ErrUserNotFound},
	} {
		guard, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(), NewAccountStatusFunc(users), time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		devices := testDevices(t, guard, users, newTestTokens(t, stubAuthClient{}, nil))
		if out, err := devices.Start(context.Background(), id, repository.SessionOrigin{}, time.Time{}); out != nil || !errors.Is(err, ErrUserBanned) {
			t.Errorf("%s: 得到 %v %v", name, out, err)
		}
		if live, _ := guard.List(context.Background(), id.String()); len(live) != 0 {
			t.Errorf("%s: 还留着 %d 条会话", name, len(live))
		}
	}
}

// slowLogins 写一条要等放行; 记下写进来的。
type slowLogins struct {
	repository.LoginRepository
	release chan struct{}
	written chan model.LoginRecord
}

func (l slowLogins) Insert(ctx context.Context, rec *model.LoginRecord) error {
	select {
	case <-l.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	l.written <- *rec
	return nil
}

// 失败的登录记录在后台写: 不让登录等它 (等的话看得出账号存不存在), 请求结束了照样写完, 关停时等得到; 同时要写的有上限。
func TestLoginRecorder_失败的在后台写(t *testing.T) {
	logins := slowLogins{release: make(chan struct{}), written: make(chan model.LoginRecord, 2*maxPendingRecords)}
	recorder := NewLoginRecorder(logins, missingUsers{err: ErrUserNotFound})
	ctx, cancel := context.WithCancel(WithRequestOrigin(context.Background(), RequestOrigin{Address: "203.0.113.9", UserAgent: "Geass/1 CFNetwork/3826.500.111 Darwin/25.0.0"}))
	id := binuuid.MustNew()

	began := time.Now()
	recorder.RecordFailure(ctx, "", LoginWrongPassword) // 对不上账号的不记
	for range maxPendingRecords + 5 {
		recorder.RecordFailure(ctx, id.String(), LoginWrongPassword)
	}
	if waited := time.Since(began); waited > time.Second {
		t.Fatalf("让登录等了 %v", waited)
	}
	cancel() // 请求结束
	short, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	recorder.Wait(short) // 还没写完也不能一直等
	close(logins.release)
	recorder.Wait(context.Background())
	if n := len(logins.written); n != maxPendingRecords {
		t.Errorf("应写 %d 条 (多出来的丢掉), 实际 %d", maxPendingRecords, n)
	}
	if rec := <-logins.written; rec.UserID != id || rec.IPAddress != "203.0.113.9" || rec.DeviceInfo != "Geass iOS" || rec.LoginStatus != model.LoginStatusFailed || rec.FailureReason != "密码错误" {
		t.Errorf("写进去的不对: %+v", rec)
	}
}
