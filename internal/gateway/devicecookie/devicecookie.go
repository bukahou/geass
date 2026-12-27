// Package devicecookie 把「登录过的设备」的凭据存在浏览器的 cookie 里。
//
// 凭据由 user 服务 (身份内核) 签发与核对, 网关只管存取: 请求带来的原样交下去, 下游给了新的就盖掉原来的。
// 有了它, 知道用户名的人连着输错, 锁不住本人登录过的设备。它不能代替密码。
//
//   - 下游没给新的 (空串) 时不动原来的, 退出登录时也不删: 删了, 下次登录又成了新设备。
//   - ⛔ 与验证码同级: 不进日志与追踪。
package devicecookie

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

const (
	// secureName 线上的名字。带 __Host- 前缀的 cookie, 浏览器只收本域名自己经 https 设的, 别的子域名盖不掉它。
	secureName = "__Host-geass_device"
	// localName 本机用 http 开发时的名字: 那时浏览器不收 (Safari) 上面那种。
	localName = "geass_device"
)

type jar struct {
	w     http.ResponseWriter
	held  string
	local bool
}

type jarKey struct{}

// Attach 读出请求带来的凭据, 并让处理函数能存下新的一段 (Store)。必须在写响应之前。
func Attach(ctx context.Context, w http.ResponseWriter, r *http.Request) context.Context {
	j := &jar{w: w, local: isLoopback(r.Host)}
	if c, err := r.Cookie(j.name()); err == nil && len(c.Value) <= localaccount.MaxDeviceCredentialsBytes {
		j.held = c.Value
	}
	return context.WithValue(ctx, jarKey{}, j)
}

// Held 这台设备带来的凭据; 没有时是空串 (下游当成新设备)。
func Held(ctx context.Context) string {
	if j, ok := ctx.Value(jarKey{}).(*jar); ok {
		return j.held
	}
	return ""
}

// Store 存下新的整段凭据; 空串 = 下游没给, 不动原来的。
func Store(ctx context.Context, credentials string) {
	j, ok := ctx.Value(jarKey{}).(*jar)
	if !ok || credentials == "" {
		return
	}
	http.SetCookie(j.w, &http.Cookie{
		Name: j.name(), Value: credentials, Path: "/", MaxAge: int(localaccount.DeviceCredentialsMaxAge / time.Second),
		HttpOnly: true, Secure: !j.local, SameSite: http.SameSiteLaxMode,
	})
}

func (j *jar) name() string {
	if j.local {
		return localName
	}
	return secureName
}

// isLoopback 请求打的是不是本机 (localhost、127.0.0.1)。Host 是客户端写的, 但写错只影响他自己收到哪一种 cookie:
// 线上的地址永远只认、只发带前缀的那一种。
func isLoopback(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}
