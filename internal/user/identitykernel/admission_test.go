package identitykernel

import (
	"context"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// ⭐ TestParseAdmission_无法识别的取值必须报错
//
// 这是本函数最重要的性质。回退是这类开关最典型的失效方式:
// 一个拼错的策略名若静默变成"谁都能注册", 配置文件里还明明白白写着
// 一条看起来很严的规则 —— 没有任何症状提示它没生效。
func TestParseAdmission_无法识别的取值必须报错(t *testing.T) {
	// 都是很可能真的被写出来的拼法。
	for _, spec := range []string{
		"", "ALL", "All", "any", "open", "closed", "deny",
		"domain:a.com", // 少个 s
		"domains",      // 少个冒号
		"domains:",     // 冒号后面空的
		"domains: ,",   // 只有空白
		"all,none",
	} {
		t.Run(spec, func(t *testing.T) {
			got, err := ParseAdmission(spec)
			if err == nil {
				t.Fatalf("取值 %q 被接受了 (得到 %T) —— 拼错必须在启动时可见, "+
					"⛔ 不得回退到任何默认策略", spec, got)
			}
			if got.Policy() != nil {
				t.Errorf("报错时不应当同时返回一个可用的策略, 得到 %+v", got)
			}
		})
	}
}

// 本地注册与第三方首次登录用的是同一份准入: 同一个邮箱在两边必须是同一个答案。
func TestParseAdmission_两种建号同一个答案(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		spec                    string
		wantInside, wantOutside bool
	}{
		{"all", true, true},
		{"none", false, false},
		{"domains:bukahou.com", true, false},
		{"domains:bukahou.com,example.org", true, false},
		{"domains:BUKAHOU.COM", true, false},  // 大小写不敏感
		{"domains:@bukahou.com", true, false}, // 容忍多写的 @
		{"domains: bukahou.com ", true, false},
		{"domains:bukahou.com,,", true, false}, // 多写的逗号
	}
	for _, c := range cases {
		t.Run(c.spec, func(t *testing.T) {
			admission, err := ParseAdmission(c.spec)
			if err != nil {
				t.Fatalf("取值 %q 应当被接受: %v", c.spec, err)
			}
			register, upstream := admission.Policy(), admission.forKernel()
			for email, want := range map[string]bool{"a@bukahou.com": c.wantInside, "a@example.com": c.wantOutside} {
				if err := register.Admit(ctx, localaccount.AdmitRequest{Email: email}); (err == nil) != want {
					t.Errorf("%s 注册: 放行=%v, 期望 %v", email, err == nil, want)
				}
				if got := upstream(ctx, account.UpstreamIdentity{Provider: "google", Subject: "1", Email: email, EmailVerified: true}); got != want {
					t.Errorf("%s 第三方首次登录: 放行=%v, 期望 %v", email, got, want)
				}
			}
		})
	}
}

// 一个都不准建时仍能由管理员建号; 其余的开放自助注册 (谁能注册由准入判断)。
func TestAdmission_注册方式(t *testing.T) {
	for spec, want := range map[string]localaccount.RegistrationMode{
		"all": localaccount.RegistrationOpen, "domains:a.com": localaccount.RegistrationOpen, "none": localaccount.RegistrationAdminOnly,
	} {
		admission, err := ParseAdmission(spec)
		if err != nil || admission.registration() != want {
			t.Errorf("%s: 得到 %q (%v), 期望 %q", spec, admission.registration(), err, want)
		}
	}
}

// 没给准入时不能悄悄变成「谁都能注册」。
func TestAdmission_没给准入仍是没给(t *testing.T) {
	if (Admission{}).Policy() != nil || (Admission{}).forKernel() != nil {
		t.Error("没给准入却得到了一个能用的判定")
	}
}

// TestParseAdmission_默认值必须等于当前实际行为
//
// ⚠️ 这条不是在说 "all" 是个好默认 —— 它不是。
// 它钉的是另一件事: 引入一个安全开关时, 默认值必须与【引入之前的实际行为】
// 一致, 否则一次纯粹的重构会顺手改变生产行为。要收紧应当是一次
// 单独的、显式的决定。改这条之前先确认那个决定已经做出。
func TestParseAdmission_默认值必须等于当前实际行为(t *testing.T) {
	const envDefault = "all" // 与 config.go 的 envDefault 保持一致
	a, err := ParseAdmission(envDefault)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Policy().Admit(context.Background(), localaccount.AdmitRequest{Email: "anyone@anywhere.invalid"}); err != nil {
		t.Fatalf("默认策略拒绝了注册 —— 这会让一次重构悄悄关掉线上的注册功能: %v", err)
	}
}

// TestParseAdmission_错误信息要能指导修复
func TestParseAdmission_错误信息要能指导修复(t *testing.T) {
	_, err := ParseAdmission("domains:")
	if err == nil {
		t.Fatal("应当报错")
	}
	if !strings.Contains(err.Error(), "none") {
		t.Errorf("空域名列表的报错应当提示改用 \"none\", 实际: %v", err)
	}
}
