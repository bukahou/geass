package service

import "strings"

// deviceLabel 把 User-Agent 解析成登录设备页上的可读名称: "Chrome · macOS" / "Geass iOS"。
//
// ⭐ 解析放在 user 服务 (领域规则), ⛔ 不交给前端 —— 前后端各解析一遍必然漂移。
// ⭐ 只做【展示】用的粗分类, ⛔ 不是设备指纹, 也不参与任何安全判断 (UA 可以随意伪造)。
// ⚠️ 认不出时返回空串, 页面据此显示「未知设备」—— ⛔ 不要把原始 UA 长串当名字存进去。
func deviceLabel(ua string) string {
	if ua == "" {
		return ""
	}
	// iOS App: URLSession 默认 UA 形如 "Geass/1 CFNetwork/1498 Darwin/24.0.0"
	if strings.Contains(ua, "CFNetwork") && strings.Contains(ua, "Darwin") {
		return "Geass iOS"
	}
	browser := firstMatch(ua, []labelRule{
		{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"CriOS/", "Chrome"},
		{"Chrome/", "Chrome"}, {"Version/", "Safari"},
	})
	os := firstMatch(ua, []labelRule{
		{"iPhone", "iOS"}, {"iPad", "iPadOS"}, {"Android", "Android"}, {"Windows", "Windows"},
		{"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"},
	})
	switch {
	case browser != "" && os != "":
		return browser + " · " + os
	case browser != "":
		return browser
	default:
		return os
	}
}

// labelRule: UA 里出现 token 就判为 name。⚠️ 规则有先后 —— Edge/Opera 的 UA 里也带 "Chrome/",
// Chrome 的 UA 里也带 "Safari/", 所以更具体的必须排在前面。
type labelRule struct{ token, name string }

func firstMatch(ua string, rules []labelRule) string {
	for _, r := range rules {
		if strings.Contains(ua, r.token) {
			return r.name
		}
	}
	return ""
}

// sessionDeviceInfo 决定会话 / 登录记录的 device_info: 有 UA 就解析; 没有才用调用方给的 deviceInfo。
// 凡是新建会话的路径 (登录、改密 / 改邮箱后重签当前设备) 都经过这里, 设备页上同一台设备显示同一个名字。
// ⚠️ OIDC 路径历来把原始 UA 塞进 DeviceInfo —— 那种长串同样走解析, 不原样落库。
func sessionDeviceInfo(userAgent, deviceInfo string) string {
	if l := deviceLabel(userAgent); l != "" {
		return l
	}
	if l := deviceLabel(deviceInfo); l != "" {
		return l
	}
	if len(deviceInfo) <= 64 && !strings.Contains(deviceInfo, "Mozilla/") {
		return deviceInfo
	}
	return ""
}
