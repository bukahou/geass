package service

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bukahou/gokit/localauth"
)

// ⭐ TestNewAuthService_缺准入不予构造
//
// 准入【没有安全的隐含默认值】: 猜 AdmitAll 是把不安全悄悄变成常态,
// 猜 AdmitNone 会在没人察觉的情况下关掉注册。所以缺它就不构造 ——
// 让这个决定必须在装配处显式写出来。
//
// ⚠️ 这里其它依赖全传 nil 是【刻意的】: 它顺带证明了这条检查发生在
// 碰任何依赖【之前】。若哪天有人把它挪到后面, 这个测试会 panic 而不是失败,
// 两者都会红, 但 panic 的栈会直接指出被挪到了哪一行。
func TestNewAuthService_缺准入不予构造(t *testing.T) {
	svc, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: time.Hour},
		nil, nil, nil, nil, nil, nil, nil, nil, testGuard(t), testSessionGuard(t), localauth.NewSessionMemStore())
	if err == nil {
		t.Fatal("缺 Admission 时构造成功了 —— 那意味着运行期才会发现, " +
			"而装配时才是唯一有人在想「谁能注册」的时刻")
	}
	if svc != nil {
		t.Errorf("报错时不应当同时返回一个可用的服务, 得到 %T", svc)
	}
}

// ⭐ TestNewAuthService_缺守卫不予构造
//
// 缺守卫 = 完全没有爆破防护, 而那正是这一批改动要解决的问题。
// 同样不猜默认值 —— 没有"稍微防一点"的安全默认。
func TestNewAuthService_缺守卫不予构造(t *testing.T) {
	svc, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: time.Hour},
		nil, nil, nil, nil, nil, nil, nil, localauth.AdmitAll(), nil, testSessionGuard(t), localauth.NewSessionMemStore())
	if err == nil {
		t.Fatal("缺 Guard 时构造成功了 —— 那意味着可以悄悄跑在完全没有防护的状态下")
	}
	if svc != nil {
		t.Errorf("报错时不应当同时返回一个可用的服务, 得到 %T", svc)
	}
}

// 没给 access token 的有效期不予构造: 默认值只在配置里, 这里不兜底。阳性对照: 给了就能构造。
func TestNewAuthService_缺有效期不予构造(t *testing.T) {
	for ttl, ok := range map[time.Duration]bool{0: false, -time.Second: false, time.Minute: true} {
		_, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: ttl},
			nil, nil, nil, nil, nil, nil, nil, localauth.AdmitAll(), testGuard(t), testSessionGuard(t), localauth.NewSessionMemStore())
		if (err == nil) != ok {
			t.Errorf("有效期 %v: 应能构造=%v, 实际 %v", ttl, ok, err)
		}
	}
}

// testGuard 造一个仅供构造期检查用的守卫。
func testGuard(t *testing.T) *localauth.Guard {
	t.Helper()
	g, err := localauth.New(
		localauth.TrustCloudflare(), localauth.AdmitAll(),
		localauth.NewMemStore(), localauth.NewMemStore(),
		localauth.WithCost(bcrypt.MinCost),
	)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestNewAuthService_显式传入即可构造 —— 防止上面那条拒绝把正常装配也拦了。
func TestNewAuthService_显式传入即可构造(t *testing.T) {
	for name, a := range map[string]localauth.Admission{
		"AdmitAll":  localauth.AdmitAll(),
		"AdmitNone": localauth.AdmitNone(),
		"域名白名单":     localauth.AdmitEmailDomains("bukahou.com"),
	} {
		t.Run(name, func(t *testing.T) {
			svc, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: time.Hour},
				nil, nil, nil, nil, nil, nil, nil, a, testGuard(t), testSessionGuard(t), localauth.NewSessionMemStore())
			if err != nil {
				t.Fatalf("显式传入 %s 应当能构造: %v", name, err)
			}
			if svc == nil {
				t.Fatal("构造成功但返回了 nil")
			}
		})
	}
}

// testSessionGuard 造一个仅供构造期检查用的会话守卫 (内存存储)。
func testSessionGuard(t *testing.T) *localauth.SessionGuard {
	t.Helper()
	g, err := localauth.NewSessionGuard(
		localauth.NewSessionMemStore(),
		func(context.Context, string) (localauth.AccountStatus, error) {
			return localauth.AccountStatus{Active: true}, nil
		},
		time.Hour,
	)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// ⭐ TestNewAuthService_缺会话守卫不予构造
//
// 缺它就没有轮换、没有重放检测 —— 而那两条正是批次二的全部内容。
// ⛔ 同样不猜默认值: 没有"稍微轮换一点"的安全默认。
func TestNewAuthService_缺会话守卫不予构造(t *testing.T) {
	svc, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: time.Hour},
		nil, nil, nil, nil, nil, nil, nil, localauth.AdmitAll(), testGuard(t), nil, localauth.NewSessionMemStore())
	if err == nil {
		t.Fatal("缺 SessionGuard 时构造成功了 —— 那意味着可以悄悄跑在没有轮换、" +
			"没有重放检测的状态下")
	}
	if svc != nil {
		t.Errorf("报错时不应同时返回可用服务, 得到 %T", svc)
	}
}

// 缺续期预查的只读口同样不予构造: 没有它只能「先轮换、后签发」, 签发失败时旧 refresh 已作废。
func TestNewAuthService_缺续期预查不予构造(t *testing.T) {
	svc, err := NewAuthService(AuthServiceConfig{AccessTokenTTL: time.Hour},
		nil, nil, nil, nil, nil, nil, nil, localauth.AdmitAll(), testGuard(t), testSessionGuard(t), nil)
	if err == nil {
		t.Fatal("缺 SessionLookup 时构造成功了")
	}
	if svc != nil {
		t.Errorf("报错时不应同时返回可用服务, 得到 %T", svc)
	}
}
