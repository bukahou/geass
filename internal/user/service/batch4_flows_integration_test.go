package service

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/repository"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"github.com/bukahou/geass-v3/pkg/localauth"
)

// 批次四三条流程的【真库】端到端: 真 verification_tokens 表 + 真 users 表 + 真会话表。
//
// ⚠️ 模块单测用的是内存 store, 证明的是编排; 这里证明的是 SQL 真的写对了列、
// 唯一冲突真的被翻译、码真的一次性消费。无 GEASS_TEST_DB_DSN 时跳过。

type captureSender struct {
	mu   sync.Mutex
	msgs []localauth.VerificationMessage
}

func (c *captureSender) SendVerification(_ context.Context, m localauth.VerificationMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.msgs = append(c.msgs, m)
	return nil
}

func (c *captureSender) wait(t *testing.T, n int) localauth.VerificationMessage {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		if len(c.msgs) >= n {
			m := c.msgs[n-1]
			c.mu.Unlock()
			return m
		}
		c.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待第 %d 条消息超时", n)
	return localauth.VerificationMessage{}
}

func newBatch4Fixture(t *testing.T) (*localauth.RegistrationGuard, *localauth.RecoveryGuard, *localauth.EmailChangeGuard, *captureSender, *localauth.SessionGuard, repository.UserRepository) {
	t.Helper()
	db := openGuardTestDB(t)
	sender := &captureSender{}
	verif, err := localauth.NewVerificationGuard(
		repository.NewVerificationStore(db), sender,
		repository.NewFailureStore(db, repository.TableFailureAccount),
		repository.NewFailureStore(db, repository.TableFailureIP),
		[]byte("test-pepper-at-least-16-bytes"),
		localauth.WithSendThrottle(localauth.SendThrottle{PerAddress: 100, AddressWindow: time.Hour, PerIP: 100, IPWindow: time.Hour}),
	)
	if err != nil {
		t.Fatal(err)
	}
	accounts := repository.NewAccountStore(db)
	sessions := testSessionGuardFor(t, db)
	pg, err := localauth.NewPasswordGuard(repository.NewCredentialStore(db), sessions, localauth.NewPasswordPolicy(),
		localauth.WithPasswordCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := localauth.NewRegistrationGuard(verif, accounts, localauth.AdmitAll(), localauth.NewPasswordPolicy(),
		localauth.WithRegistrationCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := localauth.NewRecoveryGuard(verif, accounts, pg)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := localauth.NewEmailChangeGuard(verif, accounts, sessions,
		localauth.WithEmailChangeReissuer(localauth.NewDeviceReissuer(sessions, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return reg, rec, ec, sender, sessions, repository.NewUserRepository(db)
}

func Test批次四_注册到找回到改邮箱_真库(t *testing.T) {
	reg, rec, ec, sender, sessions, users := newBatch4Fixture(t)
	db := openGuardTestDB(t)
	ctx := context.Background()
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	name, mail := "b4_"+tag, "b4_"+tag+"@example.invalid"

	// ---- ③ 注册 ----
	if err := reg.SendCode(ctx, localauth.SendCodeRequest{Username: name, Email: mail, ClientIP: "1.1.1.1"}); err != nil {
		t.Fatal(err)
	}
	code := sender.wait(t, 1).Code
	out, err := reg.Register(ctx, localauth.RegistrationRequest{Username: name, Password: "Reg@2026pass", Email: mail, Code: code})
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	uid, _ := binuuid.Parse(out.UserID)
	t.Cleanup(func() {
		db.Exec("DELETE FROM user_sessions WHERE user_id = ?", uid)
		db.Exec("DELETE FROM verification_tokens WHERE subject IN (?, ?)", mail, out.UserID)
		db.Exec("DELETE FROM users WHERE id = ?", uid)
	})
	u, _ := users.GetByID(ctx, uid)
	if u == nil || !u.EmailVerified || u.Status != model.StatusActive {
		t.Fatalf("注册后用户状态不对: %+v", u)
	}
	// ⭐ 码已消费: 库里没有未消费行
	var pending int64
	db.Raw("SELECT COUNT(*) FROM verification_tokens WHERE subject = ? AND consumed_at IS NULL", mail).Scan(&pending)
	if pending != 0 {
		t.Fatalf("⛔ 注册后验证码未消费 (%d 行)", pending)
	}

	// ---- ④ 找回 ----
	tok, _, _ := sessions.Issue(ctx, localauth.SessionRecord{UserID: out.UserID})
	if err := rec.Request(ctx, mail, "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	code = sender.wait(t, 2).Code
	if _, err := rec.Complete(ctx, localauth.CompleteRequest{Address: mail, Code: code, NewPassword: "Recovered@2026"}); err != nil {
		t.Fatalf("找回失败: %v", err)
	}
	u, _ = users.GetByID(ctx, uid)
	if bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte("Recovered@2026")) != nil {
		t.Fatal("⛔ 找回后口令没变")
	}
	if u.PasswordChangedAt == nil {
		t.Fatal("⛔ 找回后 password_changed_at 仍是 NULL")
	}
	if _, err := sessions.Refresh(ctx, tok); err == nil {
		t.Fatal("⛔ 找回后旧会话还活着")
	}

	// ---- ⑩ 改邮箱 ----
	_, cur, _ := sessions.Issue(ctx, localauth.SessionRecord{UserID: out.UserID})
	newMail := "b4new_" + tag + "@example.invalid"
	if err := ec.Request(ctx, localauth.EmailChangeRequest{UserID: out.UserID, NewEmail: newMail, ClientIP: "1.1.1.1"}); err != nil {
		t.Fatal(err)
	}
	m := sender.wait(t, 3)
	if m.To != newMail {
		t.Fatalf("码应发往新地址, got %s", m.To)
	}
	u, _ = users.GetByID(ctx, uid)
	if u.EmailOrEmpty() != mail {
		t.Fatal("⛔ Request 阶段就改了库")
	}
	res, err := ec.Confirm(ctx, localauth.EmailChangeConfirm{UserID: out.UserID, Code: m.Code, CurrentSessionID: cur.ID})
	if err != nil {
		t.Fatalf("改邮箱失败: %v", err)
	}
	u, _ = users.GetByID(ctx, uid)
	if u.EmailOrEmpty() != newMail || !u.EmailVerified {
		t.Fatalf("⛔ 改邮箱后库里不对: %s verified=%v", u.EmailOrEmpty(), u.EmailVerified)
	}
	notice := sender.wait(t, 4)
	if notice.To != mail || notice.Notice != localauth.NoticeEmailChanged {
		t.Fatalf("⛔ 旧地址没收到通知: %+v", notice)
	}
	if res.Reissued.RefreshToken == "" {
		t.Fatal("⛔ 改邮箱后没有重签")
	}
	if _, err := sessions.Refresh(ctx, res.Reissued.RefreshToken); err != nil {
		t.Fatalf("⛔ 重签的会话不可用: %v", err)
	}
	// ⭐ 找回现在只认新地址
	if err := rec.Request(ctx, mail, "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	sender.mu.Lock()
	n := len(sender.msgs)
	sender.mu.Unlock()
	if n != 4 {
		t.Fatalf("⛔ 用旧地址申请找回竟然发了码 (共 %d 条消息)", n)
	}
}
