package loginreturn

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

const web = "https://web.example.test"

// 放宽到「也认一个自定义 scheme」的那道闸门。它一旦失效没有任何外部症状: 登录照常成功, 只是令牌被送去了别处。
func TestSafeNext_只认本站路径与App的回调(t *testing.T) {
	for _, next := range []string{"geass://auth/callback", "geass://auth/callback?then=/anime/123", "/", "/anime/123?ep=2"} {
		if !SafeNext(next) {
			t.Errorf("应放行却被拒: %q", next)
		}
	}
	for _, next := range []string{
		"", "geass://evil", "geass://auth/callback.evil.test", "geass://auth/callbackX", "geass://auth/callback/../../evil",
		"geass://auth/callback#x", "geass://Auth/Callback", "GEASS://auth/callback", "xgeass://auth/callback", " geass://auth/callback",
		"//evil.test", `/\evil.test`, "/\t/evil.test", "https://evil.test", "javascript:alert(1)",
	} {
		if SafeNext(next) {
			t.Errorf("应拒绝却放行: %q", next)
		}
	}
	for _, next := range []string{"/", "/auth/callback"} {
		if IsNative(next) {
			t.Errorf("本站路径被当成 App 的回调: %q", next)
		}
	}
}

// 令牌只能在 # 后面 —— 放进查询串会进访问日志与 Referer。
func TestSuccessURL_落点(t *testing.T) {
	tokens := Tokens{Access: "AT", Refresh: "RT", AccessExpiresAt: time.Now().Add(15 * time.Minute)}
	for next, want := range map[string]struct{ base, next string }{
		"geass://auth/callback":               {"geass://auth/callback", ""},
		"geass://auth/callback?then=/anime/1": {"geass://auth/callback?then=/anime/1", ""},
		"/anime/1":                            {web + "/auth/callback", "/anime/1"},
		"":                                    {web + "/auth/callback", ""},
	} {
		for _, frontend := range []string{web, web + "/"} {
			base, fragment, _ := strings.Cut(SuccessURL(frontend, tokens, next), "#")
			q, err := url.ParseQuery(fragment)
			if err != nil || base != want.base || q.Get("next") != want.next || q.Get("access_token") != "AT" || q.Get("refresh_token") != "RT" {
				t.Errorf("next=%q: 落在 %q, fragment %v (%v)", next, base, q, err)
			}
			if exp := q.Get("expires_in"); exp != "899" && exp != "900" {
				t.Errorf("next=%q: expires_in=%q, 期望剩余秒数", next, exp)
			}
		}
	}
	if u := SuccessURL(web, Tokens{Access: "AT", Refresh: "RT"}, ""); strings.Contains(u, "expires_in") {
		t.Errorf("没有到期时间却带了 expires_in: %s", u)
	}
}

func TestFailureURL_落点(t *testing.T) {
	for next, want := range map[string]string{
		"geass://auth/callback?then=/anime/1": "geass://auth/callback?oidc_error=banned",
		"/anime/1":                            web + "/auth/callback?oidc_error=banned",
		"":                                    web + "/auth/callback?oidc_error=banned",
	} {
		if got := FailureURL(web+"/", ReasonBanned, next); got != want {
			t.Errorf("next=%q: %q, 期望 %q", next, got, want)
		}
	}
}
