package identitykernel

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/internal/user/service"
)

type noMail struct{}

func (noMail) SendMessage(context.Context, messages.Message) error { return nil }

type quotaEnv struct {
	*LocalAccounts
	db *gorm.DB
}

// quotaAccounts 用生产那一份策略装配, 库是这个测试独有的 (全站合计只有一个键, 共用的库里有别的包在计)。
func quotaAccounts(t *testing.T, hourlyLimit int) (quotaEnv, error) {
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
	return quotaEnv{accounts, db}, err
}

// stranger 第 n 个来源: 每次换一个 /64。
func stranger(n int) context.Context {
	return service.WithRequestOrigin(context.Background(), service.RequestOrigin{Address: fmt.Sprintf("2001:db8:0:%x::1", n)})
}

// ⭐ 每小时全站一共寄多少封有上限, 换地址、换来源都绕不过; 三份互不相干, 上限也各是各的:
// 注册用满了, 找回与改密码照样寄; 找回能寄到第 1000 封。
func TestMailQuota_全站上限(t *testing.T) {
	const registerLimit, ownLimit = 60, 1000
	accounts, err := quotaAccounts(t, registerLimit)
	if err != nil {
		t.Fatal(err)
	}
	next := 0 // 每一封都换一个来源、换一个地址
	register := func() error {
		next++
		return accounts.Registration.Start(stranger(next), localaccount.RegistrationStart{Username: fmt.Sprintf("visitor%d", next), Email: fmt.Sprintf("visitor%d@example.test", next)})
	}
	sendAs := func(share service.MailShare) func() error {
		return func() error {
			next++
			return accounts.Recovery.Start(service.WithMailShare(stranger(next), share), localaccount.RecoveryStart{Address: fmt.Sprintf("owner%d@example.test", next)})
		}
	}
	recoverPassword, changePassword := sendAs(service.RecoveryMail), sendAs(service.PasswordChangeMail)
	allowed := func(what string, n int, send func() error) {
		t.Helper()
		for i := range n {
			if err := send(); err != nil {
				t.Fatalf("%s: 第 %d 封应寄得出, 得到 %v", what, i+1, err)
			}
		}
	}
	limited := func(what string, send func() error) {
		t.Helper()
		for range 2 {
			if err := send(); localaccount.CodeOf(err) != localaccount.CodeThrottled {
				t.Errorf("%s: 应被限, 得到 %v", what, err)
			}
		}
	}
	// 直接把某一份的数拨到 n, 不真的寄那么多
	fill := func(share service.MailShare, n int) {
		t.Helper()
		done := accounts.db.Exec("UPDATE idp_local_counters SET fail_count = ? WHERE dimension = ? AND counter_key = ?", n, localaccount.CounterSendGlobal, string(share)+":send:global")
		if done.Error != nil || done.RowsAffected != 1 {
			t.Fatalf("没拨动 %s: %v %d 行", share, done.Error, done.RowsAffected)
		}
	}

	allowed("注册", registerLimit, register)
	limited("注册用满之后", register)
	allowed("注册用满之后找回", registerLimit+2, recoverPassword)
	allowed("注册用满之后改密码", 1, changePassword)

	fill(service.RecoveryMail, ownLimit-1)
	allowed("找回的第 1000 封", 1, recoverPassword)
	limited("找回的第 1001 封", recoverPassword)
	allowed("找回用满之后改密码", 1, changePassword)
	fill(service.PasswordChangeMail, ownLimit)
	limited("改密码的第 1001 封", changePassword)

	// 过了这一小时又能寄, 下一小时的数从头计 (把起点往回拨)
	if err := accounts.db.Exec("UPDATE idp_local_counters SET first_fail_at = first_fail_at - ? WHERE dimension = ?", int64(time.Hour/time.Second), localaccount.CounterSendGlobal).Error; err != nil {
		t.Fatal(err)
	}
	allowed("下一小时注册", registerLimit, register)
	limited("下一小时注册用满之后", register)
	allowed("下一小时找回", 1, recoverPassword)
}

func TestMailQuota_没给上限不装配(t *testing.T) {
	for _, limit := range []int{0, -1} {
		if _, err := quotaAccounts(t, limit); err == nil {
			t.Errorf("上限是 %d 也装配成功", limit)
		}
	}
}
