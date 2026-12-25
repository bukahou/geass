package keywordguard

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"

	apiv2 "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/middleware"
)

// guardAt 是时钟由测试拨动的守门件。
type guardAt struct {
	*Guard
	clock time.Time
}

func newGuardAt(perMinute, burst int) *guardAt {
	g := &guardAt{Guard: NewGuard(perMinute, burst), clock: time.Unix(1_700_000_000, 0)}
	g.limiter.now = func() time.Time { return g.clock }
	return g
}

// 一次搜索请求的来历: 头名 → 值。
type origin map[string]string

func user(id string) origin { return origin{middleware.MetadataKeyUserID: id} }
func ip(addr string) origin { return origin{"CF-Connecting-IP": addr} }

func (o origin) with(name, value string) origin {
	merged := origin{name: value}
	for k, v := range o {
		merged[k] = v
	}
	return merged
}

// search 以某个来历搜一次, 返回 Retry-After 的秒数 (0 = 放行)。
func (g *guardAt) search(t *testing.T, from origin) int {
	t.Helper()
	return g.send(t, from, apiv2.SearchAllRequestObject{Params: apiv2.SearchAllParams{Q: "机密词"}})
}

func (g *guardAt) send(t *testing.T, from origin, request any) int {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/v2/search", nil)
	for k, v := range from {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	err := g.Check(context.Background(), w, r, request)
	if err == nil {
		if got := w.Header().Get("Retry-After"); got != "" {
			t.Fatalf("放行的请求不该带 Retry-After, 实际 %q", got)
		}
		return 0
	}
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("应为 resource_exhausted, 实际 %v", err)
	}
	seconds, convErr := strconv.Atoi(w.Header().Get("Retry-After"))
	if convErr != nil || seconds < 1 {
		t.Fatalf("被拦时 Retry-After 应是至少 1 的整数秒, 实际 %q", w.Header().Get("Retry-After"))
	}
	return seconds
}

// drain 把一个来源的额度用光 (下一次必被拦)。
func (g *guardAt) drain(t *testing.T, from origin) {
	t.Helper()
	for range 1000 {
		if g.search(t, from) > 0 {
			return
		}
	}
	t.Fatal("连着搜 1000 次都没有被拦")
}

func Test限流_反复刷被拦且过了说的时间能恢复(t *testing.T) {
	g := newGuardAt(6, 5) // 每 10 秒一次, 可连着 5 次
	for i := range 5 {
		if wait := g.search(t, user("a")); wait != 0 {
			t.Fatalf("第 %d 次在允许的连续次数内, 不该被拦 (要等 %d 秒)", i+1, wait)
		}
	}
	wait := g.search(t, user("a"))
	if wait != 10 {
		t.Fatalf("第 6 次应被拦并说等 10 秒, 实际 %d", wait)
	}
	for range 50 { // 被拦期间继续刷, 不该把时间越推越远
		g.search(t, user("a"))
	}
	g.clock = g.clock.Add(9 * time.Second)
	if g.search(t, user("a")) == 0 {
		t.Fatal("还没到说的时间就放行了")
	}
	g.clock = g.clock.Add(time.Second)
	if wait := g.search(t, user("a")); wait != 0 {
		t.Fatalf("过了说的 10 秒应能搜, 实际还要等 %d 秒", wait)
	}
}

func Test限流_按谁算(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second origin
		together      bool // 算作同一个来源
	}{
		{"两个用户互不影响", user("a"), user("b"), false},
		{"两个来源 IP 互不影响", ip("203.0.113.1"), ip("203.0.113.2"), false},
		{"同一个用户换了 IP 仍算一起", user("a").with("CF-Connecting-IP", "203.0.113.1"), user("a").with("CF-Connecting-IP", "203.0.113.2"), true},
		{"同一个 IP 下登录的与没登录的分开", user("a").with("CF-Connecting-IP", "203.0.113.1"), ip("203.0.113.1"), false},
		{"IPv6 同一个 /64 算一起", ip("2001:db8:1:2::1"), ip("2001:db8:1:2:ffff::9"), true},
		{"IPv6 不同的 /64 分开", ip("2001:db8:1:2::1"), ip("2001:db8:1:3::1"), false},
		{"IPv4 写成 IPv6 映射形式算一起", ip("203.0.113.1"), ip("::ffff:203.0.113.1"), true},
		{"映射形式的不同 IPv4 分开", ip("::ffff:203.0.113.1"), ip("::ffff:203.0.113.2"), false},
		{"改 X-Forwarded-For 没有用", ip("203.0.113.1").with("X-Forwarded-For", "198.51.100.1"), ip("203.0.113.1").with("X-Forwarded-For", "198.51.100.2"), true},
		{"改 X-Real-IP 没有用", ip("203.0.113.1").with("X-Real-IP", "198.51.100.1"), ip("203.0.113.1").with("X-Real-IP", "198.51.100.2"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuardAt(60, 5)
			g.drain(t, tc.first)
			if blocked := g.search(t, tc.second) > 0; blocked != tc.together {
				t.Errorf("前者用光之后, 后者被拦 = %v, 期望 %v", blocked, tc.together)
			}
		})
	}
}

// 取不到来源 IP (没经过 Cloudflare 的内部请求): 不限, 免得互不相干的访客挤在同一份额度里。
// 有登录身份时照常按用户限。
func Test限流_取不到来源IP不挤在一起(t *testing.T) {
	g := newGuardAt(60, 5)
	logs := captureLogs(t)
	for range 500 {
		if g.search(t, origin{}) > 0 {
			t.Fatal("取不到来源 IP 的请求不该互相影响")
		}
	}
	if n := strings.Count(logs.String(), "\n"); n != 1 {
		t.Errorf("取不到来源 IP 要留痕, 但一分钟只记一条, 实际 %d 条", n)
	}
	g.drain(t, user("a"))
}

func Test限流_没带关键词与超长的不计次(t *testing.T) {
	g := newGuardAt(60, 1)
	type bodyWithKeyword struct{ Body *struct{ Keyword *string } } // 请求体里叫 keyword 的写法
	empty := ""
	for range 100 {
		for _, browsing := range []any{
			bodyWithKeyword{},
			bodyWithKeyword{Body: &struct{ Keyword *string }{&empty}},
			apiv2.QueryBrowseByTypeRequestObject{},
			apiv2.SearchAllRequestObject{},
			apiv2.ListAdminWorksRequestObject{},
			apiv2.GetAdminShellRequestObject{},
		} {
			if g.send(t, user("a"), browsing) > 0 {
				t.Fatalf("没带关键词的 %T 不该被拦", browsing)
			}
		}
		tooLong := apiv2.SearchAllRequestObject{Params: apiv2.SearchAllParams{Q: strings.Repeat("長", KeywordMaxLength+1)}}
		if err := g.Check(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), tooLong); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("超长应为 invalid_argument, 实际 %v", err)
		}
	}
	if g.search(t, user("a")) > 0 {
		t.Error("上面都不计次, 这一次应放行")
	}
	word := "a"
	if g.send(t, user("a"), bodyWithKeyword{Body: &struct{ Keyword *string }{&word}}) == 0 {
		t.Error("对照: 只允许 1 次, 第 2 次应被拦 (关键词放在请求体里也算)")
	}
}

// 换着大量 IP 刷: 记录表不超过上限; 一直在刷的那个来源不会因此被挤出去而重新拿到额度; 安静下来后表会清掉。
func Test限流_记录表有上限会清理(t *testing.T) {
	g := newGuardAt(60, 5)
	g.limiter.maxSources = 1000
	attacker := ip("192.0.2.1")
	g.drain(t, attacker)
	for i := range 50_000 {
		g.search(t, ip(fmt.Sprintf("2001:db8:%x:%x::1", i>>16, i&0xffff)))
		if size := g.limiter.size(); size > 1000 {
			t.Fatalf("第 %d 个来源后表里有 %d 条, 上限 1000", i+1, size)
		}
		if i%500 == 0 && g.search(t, attacker) == 0 {
			t.Fatalf("第 %d 个来源后, 一直在刷的来源重新拿到了额度", i+1)
		}
	}
	if g.limiter.size() != 1000 {
		t.Fatalf("对照: 应该装满过, 实际 %d 条", g.limiter.size())
	}
	g.clock = g.clock.Add(time.Hour)
	g.search(t, user("a"))
	if size := g.limiter.size(); size != 1 {
		t.Errorf("一小时没动静的来源应清掉, 只剩刚来的 1 条, 实际 %d 条", size)
	}
}

// 清理不能变成「等一会儿就重置」: 还没恢复满的来源不清。
func Test限流_没恢复满的不清理(t *testing.T) {
	g := newGuardAt(1, 100) // 恢复满要 100 分钟
	g.drain(t, user("a"))
	g.clock = g.clock.Add(50 * time.Minute)
	allowed := 0
	for range 200 {
		if g.search(t, user("a")) == 0 {
			allowed++
		}
	}
	if allowed != 50 {
		t.Errorf("过了 50 分钟应恢复 50 次, 实际 %d 次", allowed)
	}
}

func Test限流_并发时不多放(t *testing.T) {
	g := newGuardAt(60, 100)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for worker := range 50 {
		wg.Go(func() {
			for i := range 40 {
				if g.search(t, user("a")) == 0 {
					allowed.Add(1)
				}
				g.search(t, ip(fmt.Sprintf("203.0.113.%d", (worker*40+i)%250)))
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 100 {
		t.Errorf("时钟不动, 允许连着 100 次, 实际放行 %d 次", allowed.Load())
	}
}

// 被拦的不逐次记: 同一来源一分钟一条, 带这段时间拦了几次; 日志里没有关键词。
func Test限流_日志按来源合并(t *testing.T) {
	logs := captureLogs(t)
	g := newGuardAt(60, 5)
	g.drain(t, user("a")) // 第 1 次被拦
	for range 300 {
		g.search(t, user("a"))
	}
	g.drain(t, user("b"))
	if n := strings.Count(logs.String(), "\n"); n != 2 {
		t.Fatalf("两个来源各记一条, 实际 %d 条:\n%s", n, logs)
	}
	g.clock = g.clock.Add(61 * time.Second)
	logs.Reset()
	g.drain(t, user("a"))
	if got := logs.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "denied=301") {
		t.Errorf("一分钟后应再记一条, 带上次之后拦的 301 次, 实际:\n%s", got)
	}
	if strings.Contains(logs.String(), "机密词") {
		t.Error("日志里不该有关键词")
	}
}

// 默认次数下, 边打字边搜碰不到上限: 每停 0.28 秒就搜一次 (客户端防抖的下限), 不歇地打满 100 个字的输入框。
func Test限流_默认次数不影响边打字边搜(t *testing.T) {
	t.Setenv("GEASS_AKASHA_COOKIE_SECURE", "true")
	t.Setenv("GEASS_GATEWAY_REVOCATION_STORE", "none")
	t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", "https://web.example.com")
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	g := newGuardAt(cfg.SearchPerMinute, cfg.SearchBurst)
	for i := range 100 {
		if wait := g.search(t, user("a")); wait > 0 {
			t.Fatalf("第 %d 次被拦了", i+1)
		}
		g.clock = g.clock.Add(280 * time.Millisecond)
	}
	g.drain(t, user("a")) // 对照: 脚本连着刷会被拦
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}
