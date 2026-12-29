package account

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/bukahou/geass/pkg/identity"
	otelx "github.com/bukahou/geass/pkg/otel"
)

const testFrontend = "https://web.example.test"

// userService 起一个只收明文 HTTP/2 的下游 (与真的 user 服务一样)。
func userService(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func forwarderTo(t *testing.T, userURL string) http.Handler {
	t.Helper()
	f, err := NewSocialLoginForwarder(userURL, testFrontend)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	f.Register(mux)
	return mux
}

func get(h http.Handler, target string, header map[string]string) *http.Response {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

// 路径、查询串、Set-Cookie、302 原样过去、原样回来; 不跟随跳转。查询串一个字节都不能改:
// 里面是授权码与状态, 被「整理」过就对不上。
func TestForward_请求与回答原样透传(t *testing.T) {
	var seen []string
	srv := userService(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Add("Set-Cookie", "geass_fed_a=1; Path=/api/auth/federation/; HttpOnly")
		w.Header().Add("Set-Cookie", "geass_fed_b=; Max-Age=0")
		w.Header().Set("Location", "https://upstream.example.test/authorize?state=s&nonce=n")
		w.WriteHeader(http.StatusFound)
	})
	gateway := forwarderTo(t, srv.URL)
	for _, target := range []string{
		"/api/auth/oidc/start?next=%2Fanime%2F1",
		"/api/auth/federation/google/start?next=geass%3A%2F%2Fauth%2Fcallback",
		"/api/auth/federation/google/callback?state=s;x&code=4%2F0Ab_c-d&scope=email+openid&bad=%zz",
	} {
		seen = nil
		resp := get(gateway, target, nil)
		if len(seen) != 1 || seen[0] != "GET "+target {
			t.Errorf("user 服务收到 %q, 期望只有一次 %q", seen, "GET "+target)
		}
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://upstream.example.test/authorize?state=s&nonce=n" {
			t.Errorf("%s: 回答 %d %q, 期望原样的跳转", target, resp.StatusCode, resp.Header.Get("Location"))
		}
		if got := resp.Header.Values("Set-Cookie"); len(got) != 2 {
			t.Errorf("%s: Set-Cookie %q, 期望两条都在", target, got)
		}
	}
}

// 只带该带的头: 内部头是网关注入的才可信, 浏览器带来的同名头一律不过去; 来源地址由网关写。
func TestForward_只带该带的头(t *testing.T) {
	var got http.Header
	srv := userService(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		http.Redirect(w, r, "/", http.StatusFound)
	})
	gateway := forwarderTo(t, srv.URL)
	forged := map[string]string{
		identity.HeaderClientIP: "198.51.100.66", identity.HeaderUserID: "forged", identity.HeaderSessionID: "forged",
		"X-User-Permissions": "*", "Authorization": "Bearer forged", "X-Forwarded-For": "198.51.100.66",
		"Cookie": "geass_fed_x=1", "User-Agent": "UA/1.0",
	}
	forged["CF-Connecting-IP"] = "203.0.113.7"
	get(gateway, "/api/auth/federation/google/callback?state=s", forged)
	for name, want := range map[string]string{
		identity.HeaderClientIP: "203.0.113.7", "Cookie": "geass_fed_x=1", "User-Agent": "UA/1.0",
		identity.HeaderUserID: "", identity.HeaderSessionID: "", "X-User-Permissions": "", "Authorization": "", "X-Forwarded-For": "", "Cf-Connecting-Ip": "",
	} {
		if v := strings.Join(got.Values(name), ","); v != want {
			t.Errorf("%s = %q, 期望 %q", name, v, want)
		}
	}
	// 认不出来源地址时不带这个头, ⛔ 不能让浏览器自己写的那个过去
	delete(forged, "CF-Connecting-IP")
	get(gateway, "/api/auth/oidc/start", forged)
	if v := got.Values(identity.HeaderClientIP); len(v) != 0 {
		t.Errorf("认不出来源地址时仍带了 %q", v)
	}
}

// user 服务不可用、出错、回答的不是跳转: 按「暂时不可用」送回发起方, 浏览器不停在报错页上。
func TestForward_失败时送回发起方(t *testing.T) {
	status := func(code int) string {
		return userService(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }).URL
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for label, userURL := range map[string]string{"连不上": gone.URL, "500": status(500), "503": status(503), "404": status(404), "200": status(200)} {
		gateway := forwarderTo(t, userURL)
		for target, want := range map[string]string{
			"/api/auth/oidc/start?next=%2Fanime%2F1":                                     testFrontend + "/auth/callback?oidc_error=upstream",
			"/api/auth/oidc/start?next=geass%3A%2F%2Fauth%2Fcallback%3Fthen%3D%2F1":      "geass://auth/callback?oidc_error=upstream",
			"/api/auth/federation/google/start?next=geass%3A%2F%2Fauth%2Fcallback":       "geass://auth/callback?oidc_error=upstream",
			"/api/auth/oidc/start?next=geass%3A%2F%2Fevil":                               testFrontend + "/auth/callback?oidc_error=upstream",
			"/api/auth/oidc/start?next=https%3A%2F%2Fevil.example":                       testFrontend + "/auth/callback?oidc_error=upstream",
			"/api/auth/federation/google/callback?code=c&next=geass://auth/callback?x=1": testFrontend + "/auth/callback?oidc_error=upstream",
		} {
			resp := get(gateway, target, nil)
			if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != want {
				t.Errorf("%s %s: %d %q, 期望跳到 %q", label, target, resp.StatusCode, resp.Header.Get("Location"), want)
			}
		}
	}
}

// 下游一直不回话: 到时限就送人回去。
func TestForward_超时(t *testing.T) {
	release := make(chan struct{})
	srv := userService(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	f, err := NewSocialLoginForwarder(srv.URL, testFrontend)
	if err != nil {
		t.Fatal(err)
	}
	f.timeout = 50 * time.Millisecond
	mux := http.NewServeMux()
	f.Register(mux)
	begun := time.Now()
	resp := get(mux, "/api/auth/oidc/start", nil)
	if resp.Header.Get("Location") != testFrontend+"/auth/callback?oidc_error=upstream" || time.Since(begun) > 5*time.Second {
		t.Errorf("等了 %s, 跳到 %q", time.Since(begun), resp.Header.Get("Location"))
	}
}

// 授权码与状态不能进日志、不能进追踪: 转发这一跳自己也要开一段 span。
func TestForward_授权码不进日志与追踪(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	recorder := tracetest.NewSpanRecorder()
	previousProvider := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previousProvider) })

	const code, state = "4-0AbSECRETcode", "SECRETstate"
	target := "/api/auth/federation/google/callback?code=" + code + "&state=" + state
	ok := userService(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusFound) })
	get(forwarderTo(t, ok.URL), target, nil)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	get(forwarderTo(t, gone.URL), target, nil)

	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("转发两次记了 %d 段 span, 期望 2 (转发这一跳要看得见)", len(spans))
	}
	for _, span := range spans {
		if text := spanText(span); strings.Contains(text, code) || strings.Contains(text, state) {
			t.Errorf("授权码或状态进了追踪: %s", text)
		}
		if text := spanText(span); !strings.Contains(text, "/api/auth/federation/google/callback") {
			t.Errorf("span 上看不出转发的是哪个地址: %s", text)
		}
	}
	if !strings.Contains(logs.String(), "第三方登录转发失败") {
		t.Fatalf("转发失败没有留痕: %s", logs.String())
	}
	if strings.Contains(logs.String(), code) || strings.Contains(logs.String(), state) {
		t.Errorf("授权码或状态进了日志: %s", logs.String())
	}

	// 对照: 普通的出站调用, span 上确实带着整个地址 —— 上面搜不到不是因为装置坏了
	recorder.Reset()
	resp, err := otelx.NewHTTPClient(5 * time.Second).Get(ok.URL + target)
	if err == nil {
		_ = resp.Body.Close()
	}
	if control := recorder.Ended(); len(control) == 0 || !strings.Contains(spanText(control[0]), code) {
		t.Fatal("对照失效: 普通出站调用的 span 里也搜不到授权码")
	}
}

func spanText(span sdktrace.ReadOnlySpan) string {
	var b strings.Builder
	b.WriteString(span.Name() + " " + span.Status().Description)
	for _, attr := range span.Attributes() {
		b.WriteString(" " + string(attr.Key) + "=" + attr.Value.Emit())
	}
	for _, event := range span.Events() {
		for _, attr := range event.Attributes {
			b.WriteString(" " + string(attr.Key) + "=" + attr.Value.Emit())
		}
	}
	return b.String()
}

// 开关写错要启动失败, 不能悄悄取某一条。
func TestSocialLoginMode_只认两种写法(t *testing.T) {
	for _, text := range []string{"akasha", "kernel"} {
		var m SocialLoginMode
		if err := m.UnmarshalText([]byte(text)); err != nil || string(m) != text {
			t.Errorf("%q: (%q, %v)", text, m, err)
		}
	}
	for _, text := range []string{"", "Kernel", "google", "kernel ", "on", "true"} {
		var m SocialLoginMode
		if err := m.UnmarshalText([]byte(text)); err == nil {
			t.Errorf("%q 被接受了", text)
		}
	}
}
