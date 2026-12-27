package service

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// 给页面的规则与内核执行的是同一套: 逐个可打印字符核对用户名的正则, 长度取生效的策略。
func TestAccountRules_与内核一致(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	rules := f.auth.AccountRules()
	if rules.UsernameMinLength != 3 || rules.UsernameMaxLength != 32 || rules.PasswordMinLength != 8 || rules.PasswordMaxLength != 128 ||
		rules.CodeLength != 6 || rules.CodeTTL != 10*time.Minute || !rules.RegistrationOpen {
		t.Errorf("规则不对: %+v", rules)
	}
	pattern := regexp.MustCompile(rules.UsernamePattern)
	accepted := 0
	for c := rune(0x20); c < 0x7f; c++ {
		name := f.tag[:8] + string(c) + "x"
		// 邮箱故意不合法: 用户名先查, 合规矩的走到邮箱才被拒 —— 什么都不存
		_, err := f.kernel.Admin.CreateAccount(ctx, localaccount.AdminCreate{Username: name, Email: "not-an-address"})
		allowed := localaccount.CodeOf(err) != localaccount.CodeInvalidUsername
		if allowed {
			accepted++
		}
		if pattern.MatchString(name) != allowed {
			t.Errorf("%q: 正则说 %v, 内核说 %v (%v)", c, !allowed, allowed, err)
		}
	}
	if accepted != 26*2+10+3 {
		t.Errorf("内核收了 %d 种字符, 这个检查可能没在检查", accepted)
	}
	for mode, open := range map[localaccount.RegistrationMode]bool{
		localaccount.RegistrationOpen: true, localaccount.RegistrationAdminOnly: false, localaccount.RegistrationInviteOnly: false, localaccount.RegistrationClosed: false,
	} {
		if got := accountRulesOf(localaccount.Policy{Registration: mode}).RegistrationOpen; got != open {
			t.Errorf("注册方式 %q: 开放 = %v", mode, got)
		}
	}
}
