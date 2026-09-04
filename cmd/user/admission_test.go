package main

import (
	"context"
	"strings"
	"testing"

	"github.com/bukahou/geass-v3/pkg/localauth"
)

// ⭐ TestBuildAdmission_无法识别的取值必须报错
//
// 这是本函数最重要的性质。回退是这类开关最典型的失效方式:
// 一个拼错的策略名若静默变成"谁都能注册", 配置文件里还明明白白写着
// 一条看起来很严的规则 —— 没有任何症状提示它没生效。
func TestBuildAdmission_无法识别的取值必须报错(t *testing.T) {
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
			got, err := buildAdmission(spec)
			if err == nil {
				t.Fatalf("取值 %q 被接受了 (得到 %T) —— 拼错必须在启动时可见, "+
					"⛔ 不得回退到任何默认策略", spec, got)
			}
			if got != nil {
				t.Errorf("报错时不应当同时返回一个可用的策略, 得到 %T", got)
			}
		})
	}
}

func TestBuildAdmission_可识别的取值(t *testing.T) {
	ctx := context.Background()
	inside := localauth.AdmitRequest{Email: "a@bukahou.com"}
	outside := localauth.AdmitRequest{Email: "a@example.com"}

	cases := []struct {
		spec        string
		wantInside  bool
		wantOutside bool
	}{
		{"all", true, true},
		{"none", false, false},
		{"domains:bukahou.com", true, false},
		{"domains:bukahou.com,example.org", true, false},
		{"domains:BUKAHOU.COM", true, false},  // 大小写不敏感
		{"domains:@bukahou.com", true, false}, // 容忍多写的 @
		{"domains: bukahou.com ", true, false},
	}

	for _, c := range cases {
		t.Run(c.spec, func(t *testing.T) {
			a, err := buildAdmission(c.spec)
			if err != nil {
				t.Fatalf("取值 %q 应当被接受: %v", c.spec, err)
			}
			if got := a.Admit(ctx, inside) == nil; got != c.wantInside {
				t.Errorf("白名单内: 放行=%v, 期望 %v", got, c.wantInside)
			}
			if got := a.Admit(ctx, outside) == nil; got != c.wantOutside {
				t.Errorf("白名单外: 放行=%v, 期望 %v", got, c.wantOutside)
			}
		})
	}
}

// TestBuildAdmission_默认值必须等于当前实际行为
//
// ⚠️ 这条不是在说 "all" 是个好默认 —— 它不是。
// 它钉的是另一件事: 引入一个安全开关时, 默认值必须与【引入之前的实际行为】
// 一致, 否则一次纯粹的重构会顺手改变生产行为。要收紧应当是一次
// 单独的、显式的决定。改这条之前先确认那个决定已经做出。
func TestBuildAdmission_默认值必须等于当前实际行为(t *testing.T) {
	const envDefault = "all" // 与 config.go 的 envDefault 保持一致
	a, err := buildAdmission(envDefault)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Admit(context.Background(),
		localauth.AdmitRequest{Email: "anyone@anywhere.invalid"}); err != nil {
		t.Fatalf("默认策略拒绝了注册 —— 这会让一次重构悄悄关掉线上的注册功能: %v", err)
	}
}

// TestBuildAdmission_错误信息要能指导修复
func TestBuildAdmission_错误信息要能指导修复(t *testing.T) {
	_, err := buildAdmission("domains:")
	if err == nil {
		t.Fatal("应当报错")
	}
	if !strings.Contains(err.Error(), "none") {
		t.Errorf("空域名列表的报错应当提示改用 \"none\", 实际: %v", err)
	}
}
