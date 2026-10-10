package service

import "testing"

func TestDeviceLabel(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36":                   "Chrome · macOS",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36 Edg/141.0.0.0":           "Edge · Windows",
		"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:143.0) Gecko/20100101 Firefox/143.0":                                                          "Firefox · Linux",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1": "Safari · iOS",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/141.0 Mobile/15E148 Safari/604.1":  "Chrome · iOS",
		"Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Mobile Safari/537.36":                   "Chrome · Android",
		"Geass/1 CFNetwork/3826.500.111 Darwin/25.0.0": "Geass iOS",
		"curl/8.5.0": "",
		"":           "",
	}
	for ua, want := range cases {
		if got := deviceLabel(ua); got != want {
			t.Errorf("deviceLabel(%q) = %q, want %q", ua, got, want)
		}
	}
}

// OIDC 路径把原始 UA 放进 DeviceInfo —— 必须同样被解析, ⛔ 不能把长串原样落库。
func TestSessionDeviceInfo(t *testing.T) {
	raw := "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
	if got := sessionDeviceInfo(LoginInput{DeviceInfo: raw, UserAgent: raw}); got != "Chrome · macOS" {
		t.Fatalf("OIDC 路径: got %q", got)
	}
	if got := sessionDeviceInfo(LoginInput{DeviceInfo: "Mozilla/5.0 (Unknown; X) Foo/1"}); got != "" {
		t.Fatalf("认不出的 UA 长串不应原样落库: got %q", got)
	}
	if got := sessionDeviceInfo(LoginInput{}); got != "" {
		t.Fatalf("空输入: got %q", got)
	}
}
