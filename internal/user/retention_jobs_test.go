package user

import (
	"testing"
	"time"
)

// 每张只增不减的表都在清单里, 各用各的保留期 (接错一个, 那张表会按别人的保留期清)。
func TestRetentionJobs(t *testing.T) {
	got := map[string]time.Duration{}
	for _, job := range RetentionJobs(nil, RetentionKeep{Failures: 1, Verifications: 2, Sessions: 3, Logins: 4, Mail: 5}) {
		got[job.Name] = job.Keep
	}
	want := map[string]time.Duration{
		"登录失败计数(login_failures_account)": 1, "登录失败计数(login_failures_ip)": 1, "验证码": 2, "失效会话": 3, "登录历史": 4, "寄信记录": 5,
	}
	if len(got) != len(want) {
		t.Errorf("清单: %v", got)
	}
	for name, keep := range want {
		if got[name] != keep {
			t.Errorf("%s 留 %v, 应是 %v", name, got[name], keep)
		}
	}
}
