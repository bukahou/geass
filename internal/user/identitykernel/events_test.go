package identitykernel

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/audit"

	"github.com/bukahou/geass/internal/user/service"
)

type recordedFailures []string

func (r *recordedFailures) RecordFailure(_ context.Context, userID string, failure service.LoginFailure) {
	*r = append(*r, userID+"/"+[]string{"", "口令不对", "账号不能用", "账号锁着", "来源锁着"}[failure])
}

func observed(t *testing.T, e audit.Event) (line map[string]any, failures recordedFailures) {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)
	ObserveLocalAccounts(&failures)(context.Background(), e)
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("事件 %s 没有产出一条合法的日志: %q", e.Kind, buf.String())
	}
	return line, failures
}

// 只有 MCP 入口、托管服务或第二因素才发的, 本应用收不到。
func unusedHere(kind audit.Kind) bool {
	for _, prefix := range []string{"consent.", "token.", "second_factor.", "recovery_codes.", "passkey."} {
		if strings.HasPrefix(string(kind), prefix) {
			return true
		}
	}
	return false
}

// 内核的每种事件都有日志; 收得到的都写明了级别与说法 (内核加了新的种类时在这里变红)。提交上来的登录名一律不记。
func TestEvents_每种都记且写明(t *testing.T) {
	const misplacedPassword = "typed-into-the-name-field"
	for _, kind := range audit.AllKinds() {
		line, _ := observed(t, audit.Event{
			Kind: kind, UserID: "u1", Actor: "boss", Reason: "why", Attempted: misplacedPassword, Source: "203.0.113.7",
			Dimension: "account", Method: "password", Count: 3, Detail: "补充说明",
		})
		for name, want := range map[string]any{"event": string(kind), "user_id": "u1", "actor": "boss", "reason": "why", "source": "203.0.113.7", "dimension": "account", "method": "password", "count": 3.0, "detail": "补充说明"} {
			if line[name] != want {
				t.Errorf("%s: %s = %v, 期望 %v", kind, name, line[name], want)
			}
		}
		if raw, _ := json.Marshal(line); strings.Contains(string(raw), misplacedPassword) {
			t.Errorf("%s: 把提交上来的登录名记进了日志", kind)
		}
		if _, noted := eventNotes[kind]; noted == unusedHere(kind) {
			t.Errorf("%s: 写明了 = %v; 收得到的都要写明, 收不到的不用写", kind, noted)
		}
	}
}

// 要人介入的记 ERROR, 防护没生效或信没发出去记 WARN; 只看内核的 Degraded() 会漏掉后几种。
func TestEvents_级别(t *testing.T) {
	want := map[slog.Level][]audit.Kind{
		slog.LevelError: {audit.PasswordRevokeFailed, audit.AccountDeletionFailed},
		slog.LevelWarn: {
			audit.SessionReplayDetected, audit.LoginIPSourceUnavailable, audit.LoginIPStoreUnavailable, audit.LoginAccountStoreUnavailable,
			audit.SessionRevocationCheckUnavailable, audit.SessionRevocationWriteFailed, audit.PasswordBreachCheckUnavailable,
			audit.VerificationThrottleUnavailable, audit.VerificationIPUnavailable, audit.VerificationSendFailed, audit.VerificationConsumeFailed,
			audit.EmailNotifyFailed, audit.RecoveryAddressChanged, audit.RecoveryLinkInvalid, audit.PasswordRehashFailed, audit.PasswordHashBusy,
			audit.PasswordLegacyCostAboveTarget, audit.PasswordStoredParamsRejected, audit.ChallengeUnavailable, audit.StoreEvicted, audit.BackgroundTaskPanicked,
		},
		slog.LevelDebug: {audit.LoginAllowed, audit.SessionRefreshRejected, audit.VerificationCodeMismatch},
	}
	levels := map[audit.Kind]slog.Level{}
	for level, kinds := range want {
		for _, kind := range kinds {
			levels[kind] = level
		}
	}
	for _, kind := range audit.AllKinds() { // 没列出的都是 INFO
		if got := noteOf(kind).level; got != levels[kind] {
			t.Errorf("%s 的级别 = %v, 期望 %v", kind, got, levels[kind])
		}
		if kind.Degraded() && noteOf(kind).level < slog.LevelWarn {
			t.Errorf("%s: 某道防护没有生效, 至少要 WARN", kind)
		}
	}
}

// 哪些事件要写成一条失败的登录记录。
func TestEvents_失败的登录(t *testing.T) {
	for name, tc := range map[string]struct {
		event audit.Event
		want  string
	}{
		"口令不对":          {audit.Event{Kind: audit.LoginDenied, UserID: "u1"}, "u1/口令不对"},
		"账号停用":          {audit.Event{Kind: audit.LoginDenied, UserID: "u1", Reason: "account_disabled"}, "u1/账号不能用"},
		"账号锁着":          {audit.Event{Kind: audit.LoginLocked, UserID: "u1"}, "u1/账号锁着"},
		"来源锁着":          {audit.Event{Kind: audit.LoginIPBlocked, UserID: "u1"}, "u1/来源锁着"},
		"对不上账号":         {audit.Event{Kind: audit.LoginDenied, Attempted: "nobody"}, ""},
		"已登录的人改密时输错":    {audit.Event{Kind: audit.LoginDenied, UserID: "u1", Reason: "reverify"}, ""},
		"已登录的人改密时锁着":    {audit.Event{Kind: audit.LoginLocked, UserID: "u1", Reason: "reverify"}, ""},
		"登录成功 (在建会话时写)": {audit.Event{Kind: audit.LoginAllowed, UserID: "u1"}, ""},
	} {
		_, failures := observed(t, tc.event)
		if got := strings.Join(failures, ","); got != tc.want {
			t.Errorf("%s: 得到 %q, 期望 %q", name, got, tc.want)
		}
	}
}
