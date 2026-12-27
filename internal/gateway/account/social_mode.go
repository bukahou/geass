package account

import "fmt"

// SocialLoginMode 第三方登录走哪条。零值不是合法的取值, 只能经 UnmarshalText (配置解析) 或下面的常量得到。
type SocialLoginMode string

const (
	// SocialLoginAkasha 网关自己跟外部的 akasha 往返 (OIDCHandler)
	SocialLoginAkasha SocialLoginMode = "akasha"
	// SocialLoginKernel 原样转发给 user 服务, 由它内置的身份内核直连上游 (SocialLoginForwarder)
	SocialLoginKernel SocialLoginMode = "kernel"
)

// UnmarshalText 供配置库解析环境变量: 不认识的写法报错, ⛔ 不静默取某一条。
func (m *SocialLoginMode) UnmarshalText(text []byte) error {
	switch v := SocialLoginMode(text); v {
	case SocialLoginAkasha, SocialLoginKernel:
		*m = v
		return nil
	default:
		return fmt.Errorf("%q 不是合法的取值, 只能是 akasha / kernel", text)
	}
}
