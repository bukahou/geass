package identitykernel

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/gokit/localauth"
)

// Admission 准入: 谁能建号。自助注册 (gokit) 与第三方首次登录 (身份内核) 各认各的接口, 但配置只在 ParseAdmission
// 解析一次, 两边用的是同一个判定 —— 不会出现「注册关了, 用第三方登录还能建号」。
//
// 零值 = 没给准入: 两边拿到的都是 nil, 由它们拒绝装配。
type Admission struct {
	policy localaccount.Admission
	// denied 注册被拒时给用户看的说法
	denied string
}

// ParseAdmission 把配置串解析成准入判定。
//
// 取值: "all" / "none" / "domains:a.com,b.com"
//
// ⛔ 无法识别的取值报错, 不回退到某个默认: 一个拼错的策略名若静默变成「谁都能注册」, 配置里还明明白白写着
// 一条看起来很严的规则, 没有任何症状提示它没生效。
func ParseAdmission(spec string) (Admission, error) {
	switch {
	case spec == "all":
		return Admission{policy: localaccount.AdmitAll()}, nil
	case spec == "none":
		return Admission{policy: localaccount.AdmitNone(), denied: "自助注册未开启"}, nil
	case strings.HasPrefix(spec, "domains:"):
		var domains []string
		for _, d := range strings.Split(strings.TrimPrefix(spec, "domains:"), ",") {
			if d = strings.TrimSpace(d); d != "" {
				domains = append(domains, d)
			}
		}
		if len(domains) == 0 {
			return Admission{}, errors.New(`"domains:" 后面没有任何域名 —— 想关闭注册请显式写 "none"`)
		}
		policy, err := localaccount.AdmitEmailDomains(domains...)
		if err != nil {
			return Admission{}, err
		}
		return Admission{policy: policy, denied: "邮箱域名不在允许列表内"}, nil
	default:
		return Admission{}, fmt.Errorf("无法识别的准入策略 %q (可选: all / none / domains:a.com,b.com)", spec)
	}
}

// ForLocalauth 给 gokit 的注册与旧的第三方登录用的形状。
func (a Admission) ForLocalauth() localauth.Admission {
	if a.policy == nil {
		return nil
	}
	return localauth.AdmissionFunc(func(ctx context.Context, req localauth.AdmitRequest) error {
		if err := a.policy.Admit(ctx, localaccount.AdmitRequest{Email: req.Email, Provider: req.Provider, Subject: req.Subject}); err != nil {
			return localauth.NewError(localauth.CodeAdmissionDenied, a.denied)
		}
		return nil
	})
}

// forKernel 给身份内核第三方登录用的形状: 新的上游身份准不准建号。上游没说邮箱验证过的, 不把邮箱交给准入判断。
func (a Admission) forKernel() func(ctx context.Context, id account.UpstreamIdentity) bool {
	if a.policy == nil {
		return nil
	}
	return localaccount.AdmitUpstream(a.policy)
}
