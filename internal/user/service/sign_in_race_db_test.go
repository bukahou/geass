package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
)

const nextPassword = "another good password"

// liveSessions 这个账号登录中的会话数。
func (f *localFixture) liveSessions(u *model.User) (n int64) {
	f.t.Helper()
	if err := f.db.Raw("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND is_valid = 1", u.ID).Scan(&n).Error; err != nil {
		f.t.Fatal(err)
	}
	return n
}

// changePassword 本人凭寄来的验证码改口令。
func (f *localFixture) changePassword(u *model.User, next string) {
	f.t.Helper()
	ctx := context.Background()
	if err := f.svc.RequestPasswordChange(ctx, u.ID, ""); err != nil {
		f.t.Fatal(err)
	}
	if out, err := f.svc.ChangePassword(ctx, PasswordChangeInput{UserID: u.ID, Code: f.mails.nextCode(f.t), New: next}); err != nil {
		f.t.Fatalf("改口令: %+v %v", out, err)
	}
}

// ⭐ 口令对过了、会话还没写进去的那几毫秒里口令换掉 (或被去掉) 了: 换口令那一方踢会话时还没有这一条, 所以由登录这一方收回它。
// 不收回的话, 拿着旧口令的人留下一条一直能续期的登录。
func TestLogin_核对之后口令换掉了就不算登录(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	for name, meanwhile := range map[string]func(u *model.User){
		"本人改了口令": func(u *model.User) {
			f.changePassword(u, nextPassword)
		},
		"管理员去掉了口令": func(u *model.User) {
			if _, err := f.kernel.Admin.IssueSetupCode(ctx, localaccount.SetupRequest{
				UserID: account.UserID(u.ID.String()), Reason: localaccount.SetupReset, Delivery: localaccount.SetupReturn, RevokeNow: true,
			}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			u := f.account(fmt.Sprintf("race%d", len(name)), nil)
			f.beforeSession = func() { meanwhile(u) }
			out, err := f.auth.Login(ctx, LoginInput{Identifier: u.Username, Password: knownPassword})
			if localaccount.CodeOf(err) != localaccount.CodeInvalidCredentials || out != nil {
				t.Errorf("应与口令不对同一个回答, 得到 %+v %v", out, err)
			}
			if live := f.liveSessions(u); live != 0 {
				t.Errorf("还留着 %d 条登录", live)
			}
		})
	}
}

// 换了算法 (存量哈希在登录时就地升级) 不算换口令: 几处同时第一次登录, 只有一处升级成功, 每一处都要登得进。
func TestLogin_同时升级旧哈希时都登得进(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	u := f.account("legacy", nil)
	const devices = 6
	failures := make(chan error, devices)
	for range devices {
		go func() {
			_, err := f.auth.Login(ctx, LoginInput{Identifier: u.Username, Password: knownPassword})
			failures <- err
		}()
	}
	for range devices {
		if err := <-failures; err != nil {
			t.Error(err)
		}
	}
	if live := f.liveSessions(u); live != devices {
		t.Errorf("登进了 %d 处, 应是 %d", live, devices)
	}
}

// ⭐ 改口令的时刻只记到秒: 同一秒里先改口令、再用新口令登录的人不能被当成「认证之后换过」; 登进来的会话也续得了期。
func TestLogin_同一秒里先改口令再登录(t *testing.T) {
	f, ctx := newLocalFixture(t), context.Background()
	u := f.account("owner", nil)
	for attempt := 1; ; attempt++ {
		next := fmt.Sprintf("%s %d", nextPassword, attempt)
		f.db.Exec("DELETE FROM idp_local_counters WHERE counter_key = ?", "send:recover_password:"+*u.Email) // 同一个地址 60 秒里只寄一封
		if err := f.svc.RequestPasswordChange(ctx, u.ID, ""); err != nil {
			t.Fatal(err)
		}
		code := f.mails.nextCode(t)
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
		if _, err := f.svc.ChangePassword(ctx, PasswordChangeInput{UserID: u.ID, Code: code, New: next}); err != nil {
			t.Fatal(err)
		}
		out, err := f.auth.Login(ctx, LoginInput{Identifier: u.Username, Password: next})
		if err != nil {
			t.Fatalf("刚改好的口令登不进: %v", err)
		}
		var sameSecond bool
		if err := f.db.Raw("SELECT s.authenticated_at = u.password_changed_at FROM user_sessions s JOIN users u ON u.id = s.user_id WHERE u.id = ? ORDER BY s.id DESC LIMIT 1", u.ID).Scan(&sameSecond).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.auth.Refresh(ctx, out.RefreshToken, ""); err != nil {
			t.Errorf("续期: %v", err)
		}
		if sameSecond {
			return
		}
		if attempt == 5 {
			t.Fatal("5 次都没落在同一秒里, 没有验到")
		}
	}
}
