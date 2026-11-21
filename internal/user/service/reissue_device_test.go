package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

const chromeLinuxUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

type memCredentials struct {
	mu   sync.Mutex
	hash map[string]string
}

func (m *memCredentials) LoadCredential(_ context.Context, userID string) (localauth.Credential, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.hash[userID]
	return localauth.Credential{Hash: h, Active: true}, ok, nil
}

func (m *memCredentials) SaveCredential(_ context.Context, userID, hash string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hash[userID] = hash
	return nil
}

func newMemSessionGuard(t *testing.T) *localauth.SessionGuard {
	t.Helper()
	sg, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(),
		func(context.Context, string) (localauth.AccountStatus, error) {
			return localauth.AccountStatus{Active: true}, nil
		}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return sg
}

// 改密后为当前设备重签的会话, 设备名与登录时同一个解析 (「Chrome · Linux」), ⛔ 不是原始 UA 长串。
func TestUpdatePassword_重签会话的设备名经过解析(t *testing.T) {
	ctx := context.Background()
	id := binuuid.MustNew()
	hash, err := bcrypt.GenerateFromPassword([]byte("OldPass@2026"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	sg := newMemSessionGuard(t)
	pg, err := localauth.NewPasswordGuard(&memCredentials{hash: map[string]string{id.String(): string(hash)}},
		sg, localauth.NewPasswordPolicy(), localauth.WithPasswordCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	_, cur, err := sg.Issue(ctx, localauth.SessionRecord{UserID: id.String()})
	if err != nil {
		t.Fatal(err)
	}

	s := &userService{passwordGuard: pg}
	out, err := s.UpdatePassword(ctx, PasswordChangeInput{
		UserID: id, OldPassword: "OldPass@2026", NewPassword: "BrandNew@2026",
		CurrentSessionID: cur.ID, UserAgent: chromeLinuxUA, ClientIP: "203.0.113.5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.NewSession.DeviceInfo != "Chrome · Linux" || out.NewSession.ClientIP != "203.0.113.5" {
		t.Fatalf("重签会话 DeviceInfo=%q ClientIP=%q, 期望 \"Chrome · Linux\" / 203.0.113.5",
			out.NewSession.DeviceInfo, out.NewSession.ClientIP)
	}
}

type captureCode struct{ ch chan string }

func (c captureCode) SendVerification(_ context.Context, msg localauth.VerificationMessage) error {
	if msg.Code != "" {
		c.ch <- msg.Code
	}
	return nil
}

type memEmails struct{}

func (memEmails) EmailTaken(context.Context, string) (bool, error) { return false, nil }
func (memEmails) ChangeVerifiedEmail(context.Context, string, string) (string, error) {
	return "old@example.invalid", nil
}

// 改邮箱后重签的会话同样经过设备名解析, 并记下网关转交的来源 IP。
func TestConfirmEmailChange_重签会话的设备名经过解析(t *testing.T) {
	ctx := context.Background()
	id := binuuid.MustNew()
	codes := captureCode{ch: make(chan string, 1)}
	vg, err := localauth.NewVerificationGuard(localauth.NewVerificationMemStore(), codes,
		localauth.NewMemStore(), localauth.NewMemStore(), []byte("test-pepper-0123456789abcdef0123"))
	if err != nil {
		t.Fatal(err)
	}
	sg := newMemSessionGuard(t)
	eg, err := localauth.NewEmailChangeGuard(vg, memEmails{}, sg,
		localauth.WithEmailChangeReissuer(localauth.NewDeviceReissuer(sg, nil)))
	if err != nil {
		t.Fatal(err)
	}
	_, cur, err := sg.Issue(ctx, localauth.SessionRecord{UserID: id.String()})
	if err != nil {
		t.Fatal(err)
	}

	s := &userService{emailChange: eg}
	if err := s.RequestEmailChange(ctx, id, "new@example.invalid", "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	var code string
	select {
	case code = <-codes.ch:
	case <-time.After(5 * time.Second):
		t.Fatal("没收到验证码")
	}
	out, err := s.ConfirmEmailChange(ctx, ConfirmEmailChangeInput{
		UserID: id, Code: code, CurrentSessionID: cur.ID, UserAgent: chromeLinuxUA, ClientIP: "203.0.113.5",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := out.Reissued.Session
	if got.DeviceInfo != "Chrome · Linux" || got.ClientIP != "203.0.113.5" {
		t.Fatalf("重签会话 DeviceInfo=%q ClientIP=%q, 期望 \"Chrome · Linux\" / 203.0.113.5", got.DeviceInfo, got.ClientIP)
	}
}
