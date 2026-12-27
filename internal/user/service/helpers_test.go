package service

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/akasha/pkg/idp/i18n"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
	"github.com/bukahou/akasha/pkg/idp/localaccount/sqlstore"
	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

type stubAuthClient struct{}

func (stubAuthClient) Sign(context.Context, client.SignInput) (*client.SignResult, error) {
	return &client.SignResult{Token: "access", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

type nopPermRepo struct {
	repository.PermissionRepository
}

func (nopPermRepo) ListByUserID(context.Context, binuuid.ID) ([]string, error) { return nil, nil }

type nopLoginRepo struct{ repository.LoginRepository }

func (nopLoginRepo) Insert(context.Context, *model.LoginRecord) error { return nil }

// testDevices 建会话、签令牌的。
func testDevices(t *testing.T, guard *localauth.SessionGuard, users repository.UserRepository, tokens *AccessTokens) *DeviceSessions {
	t.Helper()
	devices, err := NewDeviceSessions(guard, users, tokens)
	if err != nil {
		t.Fatal(err)
	}
	return devices
}

// testSignIns 登录的收尾。
func testSignIns(t *testing.T, devices *DeviceSessions, users repository.UserRepository, perms repository.PermissionRepository, logins *LoginRecorder) *SignIns {
	t.Helper()
	signIns, err := NewSignIns(devices, users, perms, logins)
	if err != nil {
		t.Fatal(err)
	}
	return signIns
}

// testMails 收下测试内核发的信里的验证码。
type testMails struct{ codes chan string }

func (m testMails) SendMessage(_ context.Context, letter messages.Message) error {
	if letter.Code != "" {
		m.codes <- letter.Code
	}
	return nil
}

func (m testMails) nextCode(t *testing.T) string {
	t.Helper()
	select {
	case code := <-m.codes:
		return code
	case <-time.After(5 * time.Second):
		t.Fatal("没有等到带验证码的信")
		return ""
	}
}

// testKernel 连真表的身份内核 (规则与策略是内核的缺省), 它用的计数存储, 与它发的信。
func testKernel(t *testing.T, db *gorm.DB, epochs localaccount.EpochStore, clock ...func() time.Time) (*localaccount.Accounts, localaccount.CounterStore, testMails) {
	t.Helper()
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(pool, sqlstore.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	templates, err := messages.DefaultCatalog(messages.CatalogOptions{Operator: i18n.Operator{Name: "test"}, DefaultLocale: "en"})
	if err != nil {
		t.Fatal(err)
	}
	users, mails := repository.NewLocalAccountStore(db), testMails{make(chan string, 100)}
	var now func() time.Time // nil = 真的时钟
	if len(clock) > 0 {
		now = clock[0]
	}
	accounts, err := localaccount.NewAccounts(localaccount.Config{
		Clock: now,
		Users: users, Identifiers: users, Creator: users, Passwords: users,
		Flows: store, LoginCounters: store, SendCounters: store, Codes: store, LongCodes: store,
		Revoker: repository.NewSessionRevoker(db), Epochs: epochs,
		Messages: mails, Templates: templates, DefaultLocale: "en",
		Policy: localaccount.Policy{
			Identifiers:      []localaccount.IdentifierKind{localaccount.IdentifierUsername, localaccount.IdentifierEmail},
			UsernameRequired: true, Registration: localaccount.RegistrationOpen,
		},
		Admission: localaccount.AdmitAll(),
		Keys:      localaccount.KeyRing{Codes: localaccount.KeySet{Current: []byte("test-code-key-0123456789")}},
		SourceKey: func(ctx context.Context) string { return RequestOriginFrom(ctx).SourceKey() },
	})
	if err != nil {
		t.Fatal(err)
	}
	return accounts, store, mails
}
