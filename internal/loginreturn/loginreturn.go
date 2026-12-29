// Package loginreturn 第三方登录结束之后把浏览器送回哪里: 能回到哪些地址, 成功与失败的跳转地址长什么样。
//
// 网关与用户服务都要用 (谁把人送回去取决于往返在哪一步结束), 形状必须一样 —— 网页的回调页与 iOS 都按它解析,
// 所以只在这里写一份。它不认识用户、不签令牌。
package loginreturn

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/rp"
)

// nativeCallback 原生 App (iOS) 的回调地址。
//
// ⚠️ 这是【精确常量】, 不是前缀白名单: 放行任意 "geass://" 开头的地址, 等于把开放重定向的口子原样搬到自定义
// scheme 上 —— 攻击者能让服务端把令牌送到他控制的路径。
//
// ⚠️ 自定义 scheme 在 iOS 上任何 App 都能注册 (RFC 8252 §8.1)。挡住抢注的不是这个常量, 而是客户端必须用
// ASWebAuthenticationSession: 那个 API 由系统把回调直接交回发起会话的 App, 不走全局分发。
const nativeCallback = "geass://auth/callback"

// webCallbackPath 网页的回调页。成功与失败都落在这一页。
const webCallbackPath = "/auth/callback"

// Reason 登录没成功的原因码, 放在 oidc_error 里交给前端。
//
// 只给原因码, 不给文案: 直接回显文案的话, 谁都能构造一个带任意提示的链接, 借可信域名行骗。
type Reason string

const (
	// ReasonCancelled 用户在上游取消
	ReasonCancelled Reason = "cancelled"
	// ReasonState 往返状态对不上 (过期、换了浏览器、伪造的回调)。这时拿不到要回到哪里
	ReasonState Reason = "state"
	// ReasonUpstream 上游或登录服务暂时不可用
	ReasonUpstream Reason = "upstream"
	// ReasonBanned 账号已停用
	ReasonBanned Reason = "banned"
	// ReasonNotAdmitted 准入不放行, 没有建号
	ReasonNotAdmitted Reason = "not_admitted"
	// ReasonApplication 本站出错 (建号、签发……)
	ReasonApplication Reason = "application"
)

// IsNative 这个回跳目标是不是原生 App。
//
// 允许带查询串 (?then=/anime/123): 应用内目标由 App 自己挂在上面 —— 对原生 App 来说 next 本身就是终点,
// 没有第二个位置放「登录后去哪」。
func IsNative(next string) bool {
	return next == nativeCallback || strings.HasPrefix(next, nativeCallback+"?")
}

// SafeNext 登录之后能不能回到 next: 本站路径 (判据用内核的那一份, 不重写), 或原生 App 的回调。
func SafeNext(next string) bool {
	return IsNative(next) || rp.DefaultSafeNext(next)
}

// Tokens 登录成功后交给前端的令牌。
type Tokens struct {
	Access, Refresh string
	// AccessExpiresAt 零值 = 不带 expires_in
	AccessExpiresAt time.Time
}

// SuccessURL 登录成功后的跳转地址, 令牌放在 fragment (#) 里。
//
// 为什么是 fragment 而不是查询串: fragment 永远不发给服务器 —— 不进访问日志、不进 Referer、不进任何反向代理的记录。
// 代价是留在浏览器历史里; 令牌本来就存在 localStorage, 能读 location.hash 的代码也能读它, 没有多出新的攻击面。
//
// next 要先过 SafeNext; 空串 = 回默认页。
func SuccessURL(frontendBaseURL string, tokens Tokens, next string) string {
	frag := url.Values{}
	frag.Set("access_token", tokens.Access)
	frag.Set("refresh_token", tokens.Refresh)
	if !tokens.AccessExpiresAt.IsZero() {
		// 给秒数而不是绝对时间, 不受客户端时钟偏差影响
		frag.Set("expires_in", fmt.Sprintf("%d", int64(time.Until(tokens.AccessExpiresAt).Seconds())))
	}
	// 原生 App: next 本身就是终点, 不往网页拼路径, 也不再塞一个 next
	if IsNative(next) {
		return next + "#" + frag.Encode()
	}
	if next != "" {
		frag.Set("next", next)
	}
	return webCallback(frontendBaseURL) + "#" + frag.Encode()
}

// FailureURL 登录没成功时的跳转地址。发起方是原生 App 的送回 App (它收不到网页的回调页; next 自带的查询串不带回),
// 其余落到网页的回调页。
func FailureURL(frontendBaseURL string, reason Reason, next string) string {
	query := url.Values{"oidc_error": {string(reason)}}.Encode()
	if IsNative(next) {
		return nativeCallback + "?" + query
	}
	return webCallback(frontendBaseURL) + "?" + query
}

func webCallback(frontendBaseURL string) string {
	return strings.TrimRight(frontendBaseURL, "/") + webCallbackPath
}
