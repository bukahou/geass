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

// TestAuditToSlog_每个事件都必须产出日志 守的是【安静地什么都不做】这种失败。
//
// # 这个测试为什么存在
//
// ⚠️ 2026-09-05 生产实测: 批次二新增的四个 session 事件在 auditToSlog 的
// switch 里【一个 case 都没有】, 也没有 default —— 于是它们一条都不记。
// 包括 session.replay_detected, 而 guard.go 上那条注释白纸黑字写着
// "⛔ 缺了它, 用户会遇到一次无法解释的全体登出"。
//
// ⭐ 更值得记的是: auditToSlog 自己上方的注释早就预言过这次失效 ——
// "各处各维护一份清单的话, 加新 Kind 时必然漏掉某处,
//
//	而漏掉的表现正好是【告警不响】"。注释预见到了, 但没有测试兜住它,
//
// 于是它还是发生了。⭐ 一句注释拦不住的东西, 只有测试能拦。
//
// ⛔ 这个测试红了不要往 AllEventKinds 里删条目 —— 那是把网剪个洞。
func TestAuditToSlog_每个事件都必须产出日志(t *testing.T) {
	kinds := localauth.AllEventKinds()
	if len(kinds) == 0 {
		t.Fatal("AllEventKinds 为空 —— 穷举测试等于没测")
	}

	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			var buf bytes.Buffer
			// ⚠️ Debug 级 —— 部分事件刻意走 DEBUG(正常流程, 生产关闭)。
			// 用 Info 级 handler 会让它们"看起来没记", 那是测试自己的假阴性。
			restore := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&buf,
				&slog.HandlerOptions{Level: slog.LevelDebug})))
			t.Cleanup(func() { slog.SetDefault(restore) })

			auditToSlog(context.Background(), localauth.AuditEvent{
				Kind: kind, Username: "u1", ClientIP: "203.0.113.7",
				UserID: "01a06f96-1dd6-7702-80d3-b4df65d278bc",
				Detail: "已吊销 3 条会话",
			})

			out := strings.TrimSpace(buf.String())
			if out == "" {
				t.Fatalf("⛔ 事件 %s 没有产出任何日志 —— "+
					"它在生产中【不存在】, 需要查的那天什么都没有", kind)
			}

			var rec map[string]any
			if err := json.Unmarshal([]byte(out), &rec); err != nil {
				t.Fatalf("日志不是合法 JSON: %v\n%s", err, out)
			}
			// ⭐ event 字段是告警规则匹配的那一个, 缺了它日志有等于没有。
			if rec["event"] != string(kind) {
				t.Errorf("event 字段 = %v, want %s —— 告警规则匹配的就是这个字段",
					rec["event"], kind)
			}
			// ⭐⭐ Detail 必须出现。2026-09-05 生产实测它被整个丢掉了 ——
			// 丢的不只是"已吊销 N 条会话", 还有 sessionDetail 用同一字段
			// 传递的【吊销失败】: 重放判定成立却没吊销成功, 意味着攻击者
			// 那条链还活着, 而那个失败在日志里完全不可见。
			if rec["detail"] != "已吊销 3 条会话" {
				t.Errorf("⛔ 事件 %s 的 detail 字段丢了 (got %v) —— "+
					"重放时的『吊销失败』就是靠它才看得见", kind, rec["detail"])
			}
			// ⚠️ user_id 不得被塞进 username —— 否则按用户名查不到会话事件。
			if rec["user_id"] != "01a06f96-1dd6-7702-80d3-b4df65d278bc" {
				t.Errorf("事件 %s 缺 user_id 字段 (got %v)", kind, rec["user_id"])
			}
			if msg, _ := rec["msg"].(string); msg == "" {
				t.Error("msg 为空")
			} else if strings.Contains(msg, "auditToSlog 漏了 case") {
				// ⭐ default 兜住了, 但这说明 switch 缺了这个 kind 的 case。
				t.Errorf("⛔ 事件 %s 落进了 default —— "+
					"它被记下来了(default 起了作用), 但级别未经设计。"+
					"请在 auditToSlog 里为它加一个 case 并想清楚级别", kind)
			}
		})
	}
}

// TestAuditToSlog_级别分级 守的是"告警不被噪声淹掉"。
func TestAuditToSlog_级别分级(t *testing.T) {
	levelOf := func(kind localauth.EventKind) string {
		var buf bytes.Buffer
		restore := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&buf,
			&slog.HandlerOptions{Level: slog.LevelDebug})))
		defer slog.SetDefault(restore)
		auditToSlog(context.Background(), localauth.AuditEvent{Kind: kind, Username: "u1"})
		var rec map[string]any
		_ = json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &rec)
		lv, _ := rec["level"].(string)
		return lv
	}

	cases := []struct {
		kind localauth.EventKind
		want string
		why  string
	}{
		{localauth.EventSessionReplayDetected, "WARN",
			"用户为什么突然全部登出的唯一解释来源, 生产必须看得见"},
		{localauth.EventSessionRefreshRejected, "DEBUG",
			"⭐ 正常登出后的后台刷新在生产中大量发生 —— 记成 INFO 会淹掉重放"},
		{localauth.EventDenied, "INFO",
			"枚举 / 撞库告警的信号源 (单个 IP 试很多用户名); 同一 IP 到阈值后转为 ip_blocked, 量有上限"},
		{localauth.EventAllowed, "DEBUG",
			"登录成功是正常业务流程"},
		{localauth.EventIPBlocked, "INFO",
			"爆破告警的信号源"},
		{localauth.EventBreachCheckUnavailable, "WARN",
			"⭐ fail-open 的代价凭证 —— 没有它泄露库能挂三个月没人知道"},
		{localauth.EventPasswordBreached, "INFO",
			"用户选了个烂口令是正常业务流程, 且采用警告放行不中断"},
		{localauth.EventPasswordRevokeFailed, "ERROR",
			"⭐ 口令变了而旧会话还活着 —— 少数真正需要人介入的情形"},
		{localauth.EventPasswordReissueFailed, "WARN",
			"用户重新登录即可, 无安全后果"},
		{localauth.EventPasswordChanged, "INFO", "正常业务事件, 审计回溯用"},
		{localauth.EventRevocationCheckUnavailable, "WARN",
			"⭐ fail-open 的代价凭证 —— Redis 挂掉后封禁会静默退化成 900 秒延迟"},
		{localauth.EventRevocationWriteFailed, "WARN",
			"只丢及时性一层, §7.7 仍保证最终生效"},
	}
	for _, c := range cases {
		if got := levelOf(c.kind); got != c.want {
			t.Errorf("%s 级别 = %s, want %s —— %s", c.kind, got, c.want, c.why)
		}
	}
}
