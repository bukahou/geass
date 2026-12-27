package service

import (
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// AccountRules 注册、设口令的页面要的规则, 取自生效的策略: 页面照着提示, ⛔ 不在前端另写一份。
type AccountRules struct {
	RegistrationOpen                     bool // 开放自助注册
	UsernameMinLength, UsernameMaxLength int
	// UsernamePattern 整个用户名要匹配的正则
	UsernamePattern                      string
	PasswordMinLength, PasswordMaxLength int
	// CodeLength 邮箱验证码几位数字; CodeTTL 多久过期
	CodeLength int
	CodeTTL    time.Duration
}

const (
	// usernamePattern 用户名能用哪些字符。大写也收: 存的时候转成小写。
	// ⚠️ 内核只执行这条规则, 不给出它的写法; 与内核逐个字符核对的测试见 account_rules_test.go。
	usernamePattern = `^[A-Za-z0-9_.-]+$`
	// emailCodeDigits 内核的邮箱验证码固定是 6 位数字, 策略里没有这一项。
	emailCodeDigits = 6
)

func (s *authService) AccountRules() AccountRules { return accountRulesOf(s.local.Policy()) }

func accountRulesOf(p localaccount.Policy) AccountRules {
	return AccountRules{
		RegistrationOpen:  p.Registration == localaccount.RegistrationOpen,
		UsernameMinLength: p.Username.MinLength, UsernameMaxLength: p.Username.MaxLength, UsernamePattern: usernamePattern,
		PasswordMinLength: p.Password.MinLength, PasswordMaxLength: p.Password.MaxLength,
		CodeLength: emailCodeDigits, CodeTTL: p.Codes.TTL,
	}
}
