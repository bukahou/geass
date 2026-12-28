package internal

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	apiv2 "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
)

// 寄信记录的完整往返: 要一封信 → 发信服务器出各种毛病 → 库里记了什么 → 后台看到什么。

// mailReport 后台运维页的发信。
func (d *device) mailReport() apiv2.AdminMailReport {
	d.e.t.Helper()
	a := d.call(http.MethodGet, "/api/v2/admin/mail", nil)
	a.expect(d.e.t, "后台的发信", http.StatusOK, "")
	var out apiv2.AdminMailReport
	a.into(d.e.t, &out)
	return out
}

// ⭐ 每一种没寄出的, 库里记的是哪一类、后台说的是什么; 收件地址、码与发信服务器回的原文一样都不进库, 也不给页面。
func TestMail_没寄出的记成哪一类(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	boss := e.admin()
	clear := func() {
		if err := e.db.Exec("DELETE FROM mail_deliveries").Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(clear)
	for i, tc := range []struct {
		name    string
		trouble func()
		failure string // 空 = 寄出了
		says    string
		logs    string // 日志里还说得出的
	}{
		{"好的", func() { e.inbox.makeTrouble("") }, "", "", ""},
		{"告别时断开也算寄出", func() { e.inbox.makeTrouble(troubleQuit) }, "", "", ""},
		{"被拒收", func() { e.inbox.makeTrouble(troubleRefuse) }, "refused", "发信服务器拒收", "reply=550"},
		{"登录不通过", func() { e.inbox.makeTrouble(troubleAuth) }, "auth", "发信账号没通过认证", "reply=535"},
		{"连上了不说话", func() { e.inbox.makeTrouble(troubleHang) }, "timeout", "等发信服务器超时", "net read"},
		{"登录之后不说话", func() { e.inbox.makeTrouble(troubleStall) }, "timeout", "等发信服务器超时", "MAIL FROM"},
		{"登录之后断开", func() { e.inbox.makeTrouble(troubleDrop) }, "unreachable", "连不上发信服务器", "MAIL FROM"},
		{"连不上", func() { _ = e.inbox.listener.Close() }, "unreachable", "连不上发信服务器", "net dial"}, // 放最后: 关掉就开不回来
	} {
		t.Run(tc.name, func(t *testing.T) {
			clear()
			tc.trouble()
			before := time.Now().Truncate(time.Second)
			d, name := e.device(10+i), e.name(fmt.Sprintf("m%d", i))
			email := name + "@example.test"
			d.call(http.MethodPost, "/api/auth/register/send-code", fields{"username": name, "email": email}).expect(t, "发码", http.StatusNoContent, "")
			e.drain()

			var rows []model.MailDelivery
			if err := e.db.Find(&rows).Error; err != nil || len(rows) != 1 {
				t.Fatalf("应记一行, 得到 %+v %v", rows, err)
			}
			row := rows[0]
			failure := ""
			if row.Failure != nil {
				failure = *row.Failure
			}
			if row.Kind != "code:register" || row.Locale != "zh-CN" || failure != tc.failure || row.SentAt.Before(before) || row.SentAt.After(time.Now()) {
				t.Errorf("记的不对: %+v %q", row, failure)
			}

			report := boss.mailReport()
			if tc.failure == "" {
				if !report.Enabled || report.WindowDays != 7 || report.Sent != 1 || report.Failed != 0 || report.LastSentAt == nil || len(report.RecentFailures) != 0 {
					t.Errorf("后台: %+v", report)
				}
				return
			}
			if report.Sent != 0 || report.Failed != 1 || report.LastSentAt != nil || len(report.RecentFailures) != 1 ||
				report.RecentFailures[0].Letter != "注册的验证码" || report.RecentFailures[0].Reason != tc.says || !report.RecentFailures[0].At.Equal(row.SentAt) {
				t.Errorf("后台: %+v", report)
			}
			whole := strings.Join([]string{row.Kind, row.Locale, failure, report.RecentFailures[0].Letter, report.RecentFailures[0].Reason}, " ")
			if strings.Contains(whole, name) || strings.Contains(whole, "550") {
				t.Errorf("带出了收件地址或原文: %s", whole)
			}

			// ⭐ 日志说得出是哪一类、哪种信、哪种语言与够排查的线索, 说不出收件地址
			lines := e.logged("verification.send_failed")
			if len(lines) == 0 {
				t.Fatal("没寄出却没有日志")
			}
			last := lines[len(lines)-1]
			for _, want := range []string{"reason=" + tc.failure, "letter=code:register", "locale=zh-CN", tc.logs} {
				if !strings.Contains(last, want) {
					t.Errorf("日志里没有 %q: %s", want, last)
				}
			}
			if strings.Contains(e.logs.String(), email) {
				t.Errorf("日志里有收件地址: %s", last)
			}
			// 阳性对照: 同一次失败, 原来的错误里真的有收件地址
			if raw := e.inbox.rawFailure(email); tc.failure == "refused" && !strings.Contains(raw, email) {
				t.Errorf("对照不成立: 原来的错误是 %s", raw)
			}
		})
	}
}

// 只有管理员看得到; 直接调 user 服务也一样。
func TestMail_只有管理员看得到(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	d := e.device(1)
	d.call(http.MethodGet, "/api/v2/admin/mail", nil).expect(t, "没登录", http.StatusUnauthorized, "")
	d.mustLogin(e.account("plain").Username, goodPassword)
	d.call(http.MethodGet, "/api/v2/admin/mail", nil).expect(t, "不是管理员", http.StatusForbidden, "")
	if _, err := e.users.User.GetMailReport(t.Context(), asDevice(d, &userv1.GetMailReportRequest{})); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("直接调 user 服务: %v", err)
	}
	if !e.admin().mailReport().Enabled {
		t.Error("对照: 管理员应看得到")
	}
}

// 这个环境不发信: 说明白, 也不把「没真寄」记成寄出。
func TestMail_不发信的环境(t *testing.T) {
	e := newLocalEnv(t, socialOptions{silent: true})
	boss := e.admin()
	before := e.count("SELECT COUNT(*) FROM mail_deliveries")
	forgot(e.device(1), *e.account("user").Email).expect(t, "申请找回", http.StatusNoContent, "")
	e.drain()
	if n := e.count("SELECT COUNT(*) FROM mail_deliveries"); n != before {
		t.Errorf("不发信却记了 %d 行", n-before)
	}
	if got := boss.mailReport(); got.Enabled || got.Sent != 0 || got.LastSentAt != nil {
		t.Errorf("后台: %+v", got)
	}
}

// 记不进去 (表没了) 不影响发信, 只留一条日志。
func TestMail_记不进去照样寄(t *testing.T) {
	db := testdb.OpenIsolated(t, "users", "user_sessions", "user_logins", "user_permissions", "identities", "idp_schema_versions",
		"idp_local_counters", "idp_local_codes", "idp_local_flows", "mail_deliveries")
	if err := db.Exec("INSERT INTO idp_schema_versions (component, version) VALUES ('localaccount', 1)").Error; err != nil {
		t.Fatal(err)
	}
	e := newLocalEnv(t, socialOptions{userDB: db})
	if err := db.Exec("DROP TABLE mail_deliveries").Error; err != nil {
		t.Fatal(err)
	}
	name := e.name("lost")
	e.device(1).call(http.MethodPost, "/api/auth/register/send-code", fields{"username": name, "email": name + "@example.test"}).expect(t, "发码", http.StatusNoContent, "")
	if letter := e.inbox.next(); letter.To != name+"@example.test" {
		t.Errorf("寄给了 %q", letter.To)
	}
	e.drain()
	if lines := e.logged("mail.record_failed"); len(lines) != 1 || !strings.Contains(lines[0], `"level":"WARN"`) {
		t.Errorf("应有一条 WARN: %v", lines)
	}
}
