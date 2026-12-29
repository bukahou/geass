package identitykernel

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// Admission 准入: 谁能建号。自助注册与第三方首次登录认的接口不同, 但配置只在 ParseAdmission 解析一次,
// 两边用的是同一个判定 —— 不会出现「注册关了, 用第三方登录还能建号」。
//
// 零值 = 没给准入: 两边拿到的都是 nil, 由它们拒绝装配。
type Admission struct {
	policy localaccount.Admission
	// closed 一个都不准自助建号
	closed bool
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
		return Admission{policy: localaccount.AdmitNone(), closed: true}, nil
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
		return Admission{policy: policy}, nil
	default:
		return Admission{}, fmt.Errorf("无法识别的准入策略 %q (可选: all / none / domains:a.com,b.com)", spec)
	}
}

// Policy 判定本身: 本地注册与旧的第三方登录直接用它。没给准入时是 nil。
func (a Admission) Policy() localaccount.Admission { return a.policy }

// registration 本地账号能不能自助注册。一个都不准建时仍留着「只能由管理员建号」, ⛔ 不用内核的「关闭」: 那样后台也建不了号。
func (a Admission) registration() localaccount.RegistrationMode {
	if a.closed {
		return localaccount.RegistrationAdminOnly
	}
	return localaccount.RegistrationOpen
}

// forKernel 给身份内核第三方登录用的形状: 新的上游身份准不准建号。上游没说邮箱验证过的, 不把邮箱交给准入判断。
func (a Admission) forKernel() func(ctx context.Context, id account.UpstreamIdentity) bool {
	if a.policy == nil {
		return nil
	}
	return localaccount.AdmitUpstream(a.policy)
}
