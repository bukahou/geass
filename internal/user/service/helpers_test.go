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

type nopMessages struct{}

func (nopMessages) SendMessage(context.Context, messages.Message) error { return nil }

// testKernel 连真表的身份内核 (规则与策略是内核的缺省), 与它用的计数存储。
func testKernel(t *testing.T, db *gorm.DB, epochs localaccount.EpochStore, clock ...func() time.Time) (*localaccount.Accounts, localaccount.CounterStore) {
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
	users := repository.NewLocalAccountStore(db)
	var now func() time.Time // nil = 真的时钟
	if len(clock) > 0 {
		now = clock[0]
	}
	accounts, err := localaccount.NewAccounts(localaccount.Config{
		Clock: now,
		Users: users, Identifiers: users, Creator: users, Passwords: users,
		Flows: store, LoginCounters: store, SendCounters: store, Codes: store, LongCodes: store,
		Revoker: repository.NewSessionRevoker(db), Epochs: epochs,
		Messages: nopMessages{}, Templates: templates, DefaultLocale: "en",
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
	return accounts, store
}
