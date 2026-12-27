package identitykernel

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/federation"

	"github.com/bukahou/geass/internal/loginreturn"
	"github.com/bukahou/geass/internal/user/service"
)

type noSessions struct{}

func (noSessions) StartUpstreamSession(context.Context, service.UpstreamSessionInput) (*service.LoginResult, error) {
	return nil, nil
}

func validConfig(t *testing.T) SocialConfig {
	t.Helper()
	admission, err := ParseAdmission("all")
	if err != nil {
		t.Fatal(err)
	}
	return SocialConfig{
		PublicURL: "https://api.example.test", FrontendBaseURL: "https://web.example.test",
		RootSecret: "test-root-secret-0123456789abcdef", Upstream: GoogleUpstream("client-id", "client-secret"), Admission: admission,
	}
}

// 少一样或写错一样都装配不成; 准入没给时尤其不能悄悄变成「谁都能建号」。
func TestNewSocialLogin_配置不对就装配不成(t *testing.T) {
	if _, err := NewSocialLogin(validConfig(t), account.NewMemoryStore(), noSessions{}); err != nil {
		t.Fatalf("合法的配置: %v", err)
	}
	for label, breakIt := range map[string]func(*SocialConfig){
		"没有接口地址":  func(c *SocialConfig) { c.PublicURL = "" },
		"没有前端地址":  func(c *SocialConfig) { c.FrontendBaseURL = "" },
		"根密钥太短":   func(c *SocialConfig) { c.RootSecret = c.RootSecret[:31] },
		"没有客户端密钥": func(c *SocialConfig) { c.Upstream = GoogleUpstream("client-id", "") },
		"没给准入":    func(c *SocialConfig) { c.Admission = Admission{} },
	} {
		cfg := validConfig(t)
		breakIt(&cfg)
		if _, err := NewSocialLogin(cfg, account.NewMemoryStore(), noSessions{}); err == nil {
			t.Errorf("%s: 装配成功了", label)
		}
	}
}

// 身份行里存的上游名就是它: 改名等于让所有经它登录过的人变成新人。
func TestGoogleUpstream_名字与cookie前缀(t *testing.T) {
	if u := GoogleUpstream("id", "secret"); u.Name != "google" || u.IssuerURL != federation.GoogleIssuer || u.CookiePrefix != "geass_fed_" || u.Prompt != "select_account" {
		t.Errorf("上游 %q issuer=%q cookie=%q prompt=%q", u.Name, u.IssuerURL, u.CookiePrefix, u.Prompt)
	}
}

// 内核的每一种失败原因都有去处; 没见过的按本站出错, ⛔ 不把内核的码原样放给前端。
func TestReasonOf_每种原因都有对应(t *testing.T) {
	for kernel, want := range map[string]loginreturn.Reason{
		federation.ReasonCancelled: loginreturn.ReasonCancelled, federation.ReasonState: loginreturn.ReasonState,
		federation.ReasonUpstream: loginreturn.ReasonUpstream, federation.ReasonUnavailable: loginreturn.ReasonUpstream,
		federation.ReasonBanned: loginreturn.ReasonBanned, federation.ReasonNotAdmitted: loginreturn.ReasonNotAdmitted,
		federation.ReasonInternal: loginreturn.ReasonApplication, "something_new": loginreturn.ReasonApplication,
	} {
		if got := reasonOf(kernel); got != want {
			t.Errorf("%s → %s, 期望 %s", kernel, got, want)
		}
	}
}

// 事件都要落日志, 级别对得上; 会被并发调用。
func TestLogEvent_级别与字段(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	want := map[audit.Kind]string{
		audit.UpstreamSignedIn: "INFO", audit.UpstreamFailed: "INFO", audit.BackgroundTaskPanicked: "WARN",
		audit.AccountDeletionStarted: "INFO", audit.AccountDeleted: "INFO", audit.AccountDeletionFailed: "ERROR",
	}
	var wg sync.WaitGroup
	for kind := range want {
		wg.Add(1)
		go func() {
			defer wg.Done()
			logEvent(context.Background(), audit.Event{Kind: kind, Provider: "google", Reason: "state", UserID: "u-1"})
		}()
	}
	wg.Wait()
	seen := 0
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		seen++
		if kind := audit.Kind(record["event"].(string)); record["level"] != want[kind] || record["provider"] != "google" || record["user_id"] != "u-1" {
			t.Errorf("%s: %v, 期望级别 %s", kind, record, want[kind])
		}
	}
	if seen != len(want) {
		t.Errorf("记了 %d 条, 期望 %d", seen, len(want))
	}
}
