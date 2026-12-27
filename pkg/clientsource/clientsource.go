// Package clientsource 是「这个请求从哪里来」的唯一判据: 网关解析、经 RPC 传给下游、按来源计数与限流, 都用这一份。
//
// # 只认 CF-Connecting-IP
//
// 生产链路是 Cloudflare → 隧道 → Gateway API → 网关。⛔ 刻意【不】回退到 X-Forwarded-For 或 RemoteAddr:
//   - X-Forwarded-For 是客户端可以随便写的头。拿它当计数键, 每次请求换一个值就是一个全新的计数, 限流形同虚设。
//   - RemoteAddr 永远是上一跳, 对所有外部请求都是同一个值。拿它当键会把全世界折叠成一个来源,
//     到阈值后【所有人】一起被拒。
//
// 两种回退的失效方式相反, 但都让这个键失去意义; 而"看起来有个来源地址"会让人以为限流在工作 —— 比没有更危险。
//
// # 完整地址与计数键是两样东西
//
// 登录记录与设备列表显示完整地址; 计数与限流用 KeyOf 折叠过的键: 一个 IPv6 用户通常拿到整个 /64,
// 按单个地址计等于没有限制。
//
// # 认不出时是空串
//
// 下游据此跳过来源维度 (账号维度照常)。⛔ 不能换成一个固定值: 那等于把所有认不出的人算成一个来源, 会一起被锁住。
// 客户端造不出「认不出」 (经 Cloudflare 进来的请求必定带这个头), 所以跳过不是一条可以被利用的绕过;
// 但配错的部署会永久少一道防护, 因此 Resolve 必须留下一条可告警的日志。
package clientsource

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
)

// headerConnectingIP Cloudflare 写的访客地址; 客户端自己带来的同名头会被它盖掉。
const headerConnectingIP = "CF-Connecting-IP"

var (
	errMissing   = errors.New("缺少 " + headerConnectingIP + ": 请求没有经过预期的链路")
	errMalformed = errors.New(headerConnectingIP + " 不是合法的 IP 地址")
)

// Lookup 解析请求的来源地址 (完整地址, 原样), 不记日志; 给解析失败时有自己处置的调用方用。
func Lookup(r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.Header.Get(headerConnectingIP))
	if raw == "" {
		return "", errMissing
	}
	// 带区域的地址 (fe80::1%eth0) 不是访客的公网地址
	if addr, err := netip.ParseAddr(raw); err != nil || addr.Zone() != "" {
		return "", errMalformed
	}
	return raw, nil
}

// Resolve 解析请求的来源地址; 认不出返回空串并留痕。
func Resolve(ctx context.Context, r *http.Request) string {
	address, err := Lookup(r)
	if err != nil {
		// ⚠️ WARN 而非 ERROR: 服务仍然可用, 但防护已降级。⛔ 也不能只用 DEBUG —— 那样这次损失在生产上完全不可见
		slog.WarnContext(ctx, "无法解析客户端来源 IP, 登录防护的 IP 维度已降级", "err", err, "path", r.URL.Path)
		return ""
	}
	return address
}

// KeyOf 计数与限流用的键: IPv4 按单个地址, IPv6 按 /64 (给这一段的起始地址, 如 2001:db8:1:2::);
// 不是合法地址 (含空串) 返回空串。
//
// ⭐ 键本身也是一个合法地址, 再折叠一次不变: 后台列出锁着的来源、再拿着它来解锁, 用的是同一个串。
func KeyOf(address string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	network, err := addr.Prefix(64)
	if err != nil {
		return ""
	}
	return network.Addr().String()
}

type addressKey struct{}

// WithAddress 把解析好的来源地址放进 ctx。
func WithAddress(ctx context.Context, address string) context.Context {
	return context.WithValue(ctx, addressKey{}, address)
}

// AddressFrom 取出 ctx 里的来源地址; 没放过或认不出都是空串 —— 两者的处置相同 (跳过来源维度), 调用方不必区分。
func AddressFrom(ctx context.Context) string {
	address, _ := ctx.Value(addressKey{}).(string)
	return address
}
