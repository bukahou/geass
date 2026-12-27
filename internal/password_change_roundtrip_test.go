package internal

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/user/model"
)

// 改密码的完整往返: 在「账号与安全」里要验证码 → 寄到本人的邮箱 → 凭码设新的 → 全部设备退出。

// ⭐ 验证码只寄到这个人自己验证过的邮箱: 请求里带了别的地址、别人的编号, 都不看; 拿自己的登录与自己的码, 改不了别人的。
func TestPasswordChange_只能改自己的(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	mine, victim := e.account("mine"), e.account("victim")
	d, other := e.device(1).mustLogin(mine.Username, goodPassword), e.device(2).mustLogin(victim.Username, goodPassword)

	d.call(http.MethodPost, "/api/v2/me/password/start", fields{"email": *victim.Email, "userId": victim.ID.String()}).expect(t, "发码", http.StatusNoContent, "")
	letter := e.inbox.next()
	if letter.To != *mine.Email {
		t.Fatalf("寄给了 %s", letter.To)
	}
	code := letter.code(t)
	other.changePassword(code, "attacker's password").expect(t, "拿别人的码", http.StatusBadRequest, "invalid_code")
	d.call(http.MethodPost, "/api/v2/me/password", fields{"code": code, "newPassword": "a brand new password", "email": *victim.Email, "userId": victim.ID.String()}).
		expect(t, "改密", http.StatusOK, "")
	if notice := e.inbox.next(); notice.To != *mine.Email || notice.Subject != "密码已修改" || strings.Contains(notice.Text, "找回") {
		t.Errorf("改好之后的通知: %+v", notice)
	}
	e.device(3).mustLogin(mine.Username, "a brand new password")
	e.device(4).mustLogin(victim.Username, goodPassword)
	other.mustWork("别人的登录不受影响")
	e.inbox.empty(e.drain)
}

// 寄的是改密码自己的那封: 三种语言, 都没有按钮与链接, 不说「找回」。用掉的码不能再用。
func TestPasswordChange_信(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	for language, tc := range map[string]struct{ subject, lead, recovery string }{
		"zh-CN": {"改密码验证码", "在「账号与安全」里填上这个验证码，再设一个新密码。", "找回"},
		"ja":    {"パスワード変更の確認コード", "「アカウントとセキュリティ」でこの確認コードを入力し、新しいパスワードを決めてください。", "再設定"},
		"en":    {"Your password change code", "Enter this code in Account & security, then choose a new password.", "reset"},
	} {
		user := e.account("mail" + strings.ToLower(language[:2]))
		d := e.device(len(language)+int(language[0])).mustLogin(user.Username, goodPassword)
		d.language = language
		d.startPasswordChange().expect(t, "发码", http.StatusNoContent, "")
		letter := e.inbox.next()
		if letter.Language != language || letter.Subject != tc.subject || !strings.Contains(letter.Text, tc.lead) || strings.Contains(letter.Text+letter.HTML, "/recovery") || strings.Contains(letter.Text, tc.recovery) {
			t.Errorf("%s: %+v", language, letter)
		}
		code := letter.code(t)
		d.changePassword(code, "short").expect(t, "太短", http.StatusBadRequest, "password_rejected")
		d.changePassword(code, "a brand new password").expect(t, "不合要求的不把码用掉", http.StatusOK, "")
		e.inbox.next()
		d.mustLogin(user.Username, "a brand new password").changePassword(code, "one more password").expect(t, "用过的码", http.StatusBadRequest, "invalid_code")
	}
	if n := e.count("SELECT COUNT(*) FROM mail_deliveries WHERE kind = 'code:change_password'"); n < 3 {
		t.Errorf("寄信记录里改密码的只有 %d 行", n)
	}
}

// 码不对、过期、重新发过、发了之后邮箱换过: 都改不了, 旧密码照旧, 也不掉线。
func TestPasswordChange_码不能用的几种(t *testing.T) {
	e := newLocalEnv(t, socialOptions{})
	for i, tc := range []struct {
		name  string
		spoil func(user model.User, d *device, code string) (submit string)
	}{
		{"wrong", func(_ model.User, _ *device, code string) string { return code[1:] + code[:1] + "0" }},
		{"expired", func(user model.User, _ *device, code string) string {
			e.mustExec("UPDATE idp_local_codes SET expires_at = expires_at - 3600 WHERE purpose = 'recover_password' AND payload LIKE ? OR subject = ?", "%"+*user.Email, user.ID.String())
			return code
		}},
		{"resent", func(user model.User, d *device, code string) string {
			d.startPasswordChange().expect(t, "60 秒内再要一封", http.StatusTooManyRequests, "throttled")
			e.mustExec("DELETE FROM idp_local_counters WHERE dimension = 'send_address'")
			if again := d.passwordChangeCode(); again == code {
				t.Skip("两次的码碰巧相同")
			}
			return code
		}},
		{"moved", func(user model.User, _ *device, code string) string {
			e.mustExec("UPDATE users SET email = ? WHERE id = ?", "moved"+*user.Email, user.ID)
			return code
		}},
	} {
		user := e.account("bad" + tc.name)
		d := e.device(20+i).mustLogin(user.Username, goodPassword)
		d.credentials = "" // 码记在账号名下, 好直接改库里那一行
		code := d.passwordChangeCode()
		d.changePassword(tc.spoil(user, d, code), "a brand new password").expect(t, tc.name, http.StatusBadRequest, "invalid_code")
		d.mustWork(tc.name + " 之后")
		e.device(40+i).mustLogin(user.Username, goodPassword)
	}
}
