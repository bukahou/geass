package identitykernel

import (
	"context"
	"fmt"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/service"
)

type noMail struct{}

func (noMail) SendMessage(context.Context, messages.Message) error { return nil }

// quotaAccounts 用生产那一份策略装配, 库是这个测试独有的 (全站合计只有一个键, 共用的库里有别的包在计)。
func quotaAccounts(t *testing.T, hourlyLimit int) (*LocalAccounts, error) {
	t.Helper()
	db := testdb.OpenIsolated(t, "users", "idp_local_counters", "idp_local_codes", "idp_local_flows")
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	admission, err := ParseAdmission("all")
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := NewLocalAccounts(LocalConfig{
		Store: repository.NewLocalAccountStore(db), DB: pool, Revoker: repository.NewSessionRevoker(db), Messages: noMail{},
		Admission: admission, CodeKey: []byte("mail-quota-test-key"), MailHourlyLimit: hourlyLimit,
	})
	if err == nil {
		t.Cleanup(func() { _ = accounts.WaitDeliveries(context.Background()) })
	}
	return accounts, err
}

// stranger 第 n 个来源: 每次换一个 /64。
func stranger(n int) context.Context {
	return service.WithRequestOrigin(context.Background(), service.RequestOrigin{Address: fmt.Sprintf("2001:db8:0:%x::1", n)})
}

// ⭐ 每小时全站一共寄多少封有上限: 换地址、换来源都绕不过。注册用满了不连累找回, 反过来也一样。
func TestMailQuota_全站上限(t *testing.T) {
	const limit = 60
	accounts, err := quotaAccounts(t, limit)
	if err != nil {
		t.Fatal(err)
	}
	register := func(n int) error {
		return accounts.Registration.Start(stranger(n), localaccount.RegistrationStart{Username: fmt.Sprintf("visitor%d", n), Email: fmt.Sprintf("visitor%d@example.test", n)})
	}
	recoverBy := func(n int) error {
		return accounts.Recovery.Start(service.WithMailShare(stranger(n), service.RecoveryMail), localaccount.RecoveryStart{Address: fmt.Sprintf("owner%d@example.test", n)})
	}
	for name, send := range map[string]func(n int) error{"注册": register, "找回": recoverBy} {
		for n := range limit {
			if err := send(n); err != nil {
				t.Fatalf("%s第 %d 封: %v", name, n+1, err)
			}
		}
		for n := limit; n < limit+2; n++ {
			if err := send(n); localaccount.CodeOf(err) != localaccount.CodeThrottled {
				t.Errorf("%s第 %d 封应被限, 得到 %v", name, n+1, err)
			}
		}
	}
}

func TestMailQuota_没给上限不装配(t *testing.T) {
	for _, limit := range []int{0, -1} {
		if _, err := quotaAccounts(t, limit); err == nil {
			t.Errorf("上限是 %d 也装配成功", limit)
		}
	}
}
