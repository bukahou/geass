package otel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// NewHTTPClient 必须支持明文 HTTP/2 (h2c)。
//
// 为什么值得测: 这是【静默失效】的配置 —— 若哪天有人改回 http.DefaultTransport,
// 服务不会报错、测试不会红、功能完全正常, 只是所有服务间调用悄悄退回 HTTP/1.1,
// 而 gateway 作为扇出方会因连接 churn 多烧几倍 CPU。
// 2026-08-29 压测就是这么发现的: 946,700 条 span 全是 1.1, gateway 打满 97% CPU
// 而真正查库的 media 只用 15%。
//
// 用真实的 h2c 服务端做端到端验证, 而不是断言 Transport 的字段 ——
// 后者只能证明"配置写了", 前者能证明"协商真的成了"。
func TestNewHTTPClientNegotiatesH2C(t *testing.T) {
	// 服务端开 h2c, 与 pkg/server/nethttp 的配置方式一致
	srvProtocols := new(http.Protocols)
	srvProtocols.SetHTTP1(true)
	srvProtocols.SetUnencryptedHTTP2(true)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Proto)
	}))
	srv.Config.Protocols = srvProtocols
	srv.Start()
	defer srv.Close()

	resp, err := NewHTTPClient(5 * time.Second).Get(srv.URL)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if got := string(body); got != "HTTP/2.0" {
		t.Errorf("服务端看到的协议应为 HTTP/2.0, 实际 %q —— "+
			"客户端没协商上 h2c, 服务间调用会退回 HTTP/1.1 并产生连接 churn", got)
	}
	if resp.ProtoMajor != 2 {
		t.Errorf("响应协议应为 HTTP/2, 实际 HTTP/%d.%d", resp.ProtoMajor, resp.ProtoMinor)
	}
}

// h2c-only 是【刻意取舍】: 标准库规定 Protocols 同时含 HTTP1 时, 明文请求仍走 1.1,
// 故 h2c 与自动回落不可兼得。本 client 只用于集群内服务间调用, 全部下游都由同一份
// pkg/server/nethttp 启动并开了 h2c, 不存在"某个下游不支持"的情形。
//
// 本测试锁住这个取舍: 对【不支持 h2c】的服务端应当失败, 而不是悄悄回落 ——
// 悄悄回落会让"以为在用 HTTP/2"变成一个查不出来的误解。
func TestNewHTTPClientIsH2COnlyByDesign(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Proto)
	})) // 默认只有 HTTP/1.1
	defer srv.Close()

	resp, err := NewHTTPClient(3 * time.Second).Get(srv.URL)
	if err == nil {
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("对纯 HTTP/1.1 服务端本应失败(h2c-only 是刻意的), 实际成功并返回 %q —— "+
			"若这里通过了, 说明 Protocols 里混进了 HTTP1, 那么【所有】明文请求都会退回 1.1", string(body))
	}
}

// 连接池与协议集必须显式配置, 且能被直接验证 (不靠 skip 蒙混)。
func TestH2CTransportConfig(t *testing.T) {
	tr := newH2CTransport()

	if tr.MaxIdleConnsPerHost < 50 {
		t.Errorf("MaxIdleConnsPerHost=%d 过小 —— 默认值 2 是 HTTP/1.1 时代的设定, 会导致连接 churn",
			tr.MaxIdleConnsPerHost)
	}
	if tr.Protocols == nil {
		t.Fatal("Protocols 未设置 —— 明文请求会退回 HTTP/1.1")
	}
	if !tr.Protocols.UnencryptedHTTP2() {
		t.Error("未启用 UnencryptedHTTP2, h2c 不会生效")
	}
	if tr.Protocols.HTTP1() {
		t.Error("Protocols 含 HTTP1 —— 标准库规定此时明文请求【仍走 1.1】, h2c 形同虚设")
	}
}
