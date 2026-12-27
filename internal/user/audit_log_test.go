package user

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/bukahou/gokit/localauth"
)

func sessionEventLog(t *testing.T, e localauth.AuditEvent) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)
	logSessionEvent(context.Background(), e)
	var out map[string]any
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("事件 %s 没有产出一条合法的日志: %q", e.Kind, buf.String())
	}
	return out
}

// 会话守卫的每种事件都要有一条日志, 带着告警认的 event、是谁、与说明 (「吊销失败」就靠它看得见); 提交上来的登录名不记。
func TestLogSessionEvent_每种都记(t *testing.T) {
	const misplacedPassword = "typed-into-the-name-field"
	for _, kind := range localauth.AllEventKinds() {
		out := sessionEventLog(t, localauth.AuditEvent{Kind: kind, Username: misplacedPassword, UserID: "u1", Detail: "已吊销 3 条会话"})
		if out["event"] != string(kind) || out["user_id"] != "u1" || out["detail"] != "已吊销 3 条会话" || out["msg"] == "" {
			t.Errorf("事件 %s 的日志不全: %v", kind, out)
		}
		for name, value := range out {
			if s, _ := value.(string); strings.Contains(s, misplacedPassword) {
				t.Errorf("事件 %s 把提交上来的登录名记进了 %s", kind, name)
			}
		}
	}
}

func TestLogSessionEvent_级别(t *testing.T) {
	for kind, want := range map[localauth.EventKind]string{
		localauth.EventSessionReplayDetected:  "WARN",  // 用户为什么突然全部登出的唯一解释来源
		localauth.EventSessionRefreshRejected: "DEBUG", // 正常登出后的后台续期大量发生, 记成 INFO 会淹掉重放
		localauth.EventSessionAccountInactive: "INFO",
		localauth.EventSessionPasswordChanged: "INFO",
	} {
		if got := sessionEventLog(t, localauth.AuditEvent{Kind: kind})["level"]; got != want {
			t.Errorf("%s 的级别 = %v, 期望 %s", kind, got, want)
		}
	}
}
