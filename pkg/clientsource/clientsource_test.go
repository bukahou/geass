package clientsource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func requestWith(headers map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	return r
}

// 只认 CF-Connecting-IP: 别的头与上一跳的地址都不当来源 (前者客户端随便写, 后者所有人都一样)。
func TestResolve_只认Cloudflare写的地址(t *testing.T) {
	for name, tc := range map[string]struct {
		headers map[string]string
		want    string
	}{
		"IPv4":         {map[string]string{"CF-Connecting-IP": "203.0.113.7"}, "203.0.113.7"},
		"IPv6 原样, 不折叠": {map[string]string{"CF-Connecting-IP": "2001:db8:1:2:3:4:5:6"}, "2001:db8:1:2:3:4:5:6"},
		"首尾空白":         {map[string]string{"CF-Connecting-IP": " 203.0.113.7 "}, "203.0.113.7"},
		"没有":           {nil, ""},
		"只有 XFF":       {map[string]string{"X-Forwarded-For": "203.0.113.9", "X-Real-Ip": "203.0.113.9"}, ""},
		"伪造的 XFF 不影响":  {map[string]string{"CF-Connecting-IP": "203.0.113.7", "X-Forwarded-For": "198.51.100.1"}, "203.0.113.7"},
		"不是地址":         {map[string]string{"CF-Connecting-IP": "unknown"}, ""},
		"一串地址":         {map[string]string{"CF-Connecting-IP": "203.0.113.7, 203.0.113.8"}, ""},
		"地址带端口":        {map[string]string{"CF-Connecting-IP": "203.0.113.7:1234"}, ""},
		"带区域的链路本地地址不要": {map[string]string{"CF-Connecting-IP": "fe80::1%eth0"}, ""},
	} {
		if got := Resolve(context.Background(), requestWith(tc.headers)); got != tc.want {
			t.Errorf("%s: 得到 %q, 期望 %q", name, got, tc.want)
		}
	}
}

// 计数键: 同一个 /64 是一个来源, 不同的 /64 不是; IPv4 与它的 IPv6 映射写法是同一个。
func TestKeyOf_IPv6按64折叠(t *testing.T) {
	for address, want := range map[string]string{
		"203.0.113.7":               "203.0.113.7",
		"::ffff:203.0.113.7":        "203.0.113.7",
		"2001:db8:1:2:3:4:5:6":      "2001:db8:1:2::",
		"2001:DB8:1:2::ffff":        "2001:db8:1:2::",
		"2001:db8:1:3::1":           "2001:db8:1:3::",
		"":                          "",
		"unknown":                   "",
		"203.0.113.7, 198.51.100.1": "",
	} {
		got := KeyOf(address)
		if got != want {
			t.Errorf("KeyOf(%q) = %q, 期望 %q", address, got, want)
		}
		if again := KeyOf(got); again != got {
			t.Errorf("KeyOf(%q) 再折叠一次变成了 %q", got, again)
		}
	}
}

func TestAddressFrom_没放过是空串(t *testing.T) {
	if got := AddressFrom(context.Background()); got != "" {
		t.Errorf("得到 %q", got)
	}
	if got := AddressFrom(WithAddress(context.Background(), "203.0.113.7")); got != "203.0.113.7" {
		t.Errorf("得到 %q", got)
	}
}
