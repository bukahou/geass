package contractcheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	contract "github.com/bukahou/geass/api/openapi"
)

// harness 一个 Checker、它的日志、与它后面的处理函数。
type harness struct {
	*Checker
	logs    *bytes.Buffer
	handler http.Handler
	calls   int
	body    []byte // 处理函数读到的请求体
	bodyErr error
	seen    *http.Request
}

func newHarness(t *testing.T, spec []byte, mode Mode, next http.HandlerFunc) *harness {
	t.Helper()
	h := &harness{logs: &bytes.Buffer{}}
	// 不写时间: 下面要查日志里有没有请求里的值, 时间戳的小数部分可能恰好含有那几个数字
	noTime := func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}
	logger := slog.New(slog.NewJSONHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: noTime}))
	reject := func(w http.ResponseWriter, _ *http.Request, err error) {
		w.WriteHeader(http.StatusBadRequest)
		var ce *connect.Error
		if errors.As(err, &ce) {
			_ = json.NewEncoder(w).Encode(map[string]string{"code": ce.Code().String(), "message": ce.Message()})
		}
	}
	checker, err := New(spec, mode, reject, logger)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	h.Checker = checker
	h.handler = checker.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.calls++
		h.seen = r
		h.body, h.bodyErr = io.ReadAll(r.Body)
		if next != nil {
			next(w, r)
		}
	}))
	return h
}

func (h *harness) do(method, target, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body == "" {
		r.Body = http.NoBody
	} else {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		if header[i+1] == "" {
			r.Header.Del(header[i])
			continue
		}
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}

// entries 日志里全部不合契约的记录。
func (h *harness) entries(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(h.logs.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("日志不是 JSON: %s", line)
		}
		if e["event"] == EventViolation {
			out = append(out, e)
		}
	}
	return out
}

// 每一类约束各一例, 用的是线上那份契约: 只记日志时照常处理、日志写明哪个参数违反哪一条;
// 拦截时 400、不走到处理函数、说明里没有请求的值。
func TestEachConstraint(t *testing.T) {
	const progress = "/api/v2/me/playback/progress"
	for _, c := range []struct {
		name, method, target, body string
		in, field, rule            string
		message                    string
	}{
		{"必填的参数没带", "GET", "/api/v2/search?limit=5", "", "query", "q", "required", "参数 q 没有填"},
		{"参数是空的", "GET", "/api/v2/search?q=", "", "query", "q", "minLength", "参数 q 太短, 至少 1 个字"},
		{"超过最大值", "GET", "/api/v2/search?q=a&limit=7654", "", "query", "limit", "maximum", "参数 limit 超过最大值 20"},
		{"小于最小值", "GET", "/api/v2/search?q=a&limit=-7654", "", "query", "limit", "minimum", "参数 limit 小于最小值 1"},
		{"超出整数范围", "GET", "/api/v2/admin/works?page=99999999999", "", "query", "page", "type", "参数 page 类型不对"},
		{"类型不对", "GET", "/api/v2/search?q=a&limit=qwerty", "", "query", "limit", "type", "参数 limit 类型不对"},
		{"参数太长", "GET", "/api/v2/search?q=" + strings.Repeat("qwerty", 40), "", "query", "q", "maxLength", "参数 q 太长, 最多 200 个字"},
		{"枚举", "GET", "/api/v2/browse/featured?domain=qwerty", "", "query", "domain", "enum", "参数 domain 不在可选的取值里"},
		{"路径里的枚举", "GET", "/api/v2/browse/qwerty/recent", "", "path", "mediaType", "enum", "参数 mediaType 不在可选的取值里"},
		{"路径里的范围", "GET", "/api/v2/detail/anime/-7654", "", "path", "id", "minimum", "参数 id 小于最小值 1"},
		{"uuid 格式", "GET", "/api/v2/admin/accounts/qwerty", "", "path", "userId", "format", "参数 userId 格式不对, 应为 uuid"},
		{"请求体没带", "POST", "/api/v2/me/favorites", "", "body", "", "required", "请求体没有填"},
		{"请求体不是 JSON", "POST", "/api/v2/me/favorites", `{"mediaType": qwerty`, "body", "", "json", "请求体不是合法的 JSON"},
		{"请求体缺字段", "POST", "/api/v2/me/favorites", `{"mediaType":"anime"}`, "body", "mediaId", "required", "字段 mediaId 没有填"},
		{"嵌在 allOf 里的字段缺了", "PUT", progress, `{"mediaType":"anime","mediaId":7654,"totalSeconds":10}`, "body", "watchedSeconds", "required", "字段 watchedSeconds 没有填"},
		{"嵌在 allOf 里的字段范围", "PUT", progress, `{"mediaType":"anime","mediaId":1,"watchedSeconds":-7654,"totalSeconds":10}`, "body", "watchedSeconds", "minimum", "字段 watchedSeconds 小于最小值 0"},
		{"请求体的类型", "POST", "/api/v2/me/favorites", `{"mediaType":"anime","mediaId":"qwerty"}`, "body", "mediaId", "type", "字段 mediaId 类型不对"},
		{"请求体是 null", "POST", "/api/v2/me/collections", `{"name":null}`, "body", "name", "nullable", "字段 name 不能是 null"},
		{"数组太长", "POST", "/api/v2/browse/voice/query", `{"voiceType":"hanmai","durations":["short","short","short","short","short"]}`, "body", "durations", "maxItems", "字段 durations 太多, 最多 4 项"},
		{"数组里的字段", "POST", "/api/v2/browse/movie/query", `{"facets":[{"field":"director","value":"a"},{"field":"qwerty","value":"b"}]}`, "body", "facets[].field", "enum", "字段 facets[].field 不在可选的取值里"},
	} {
		t.Run(c.name, func(t *testing.T) {
			logOnly := newHarness(t, contract.GatewayV2, ModeLog, nil)
			if w := logOnly.do(c.method, c.target, c.body); w.Code != http.StatusOK || logOnly.calls != 1 {
				t.Fatalf("只记日志时应照常处理: status=%d calls=%d", w.Code, logOnly.calls)
			}
			if string(logOnly.body) != c.body {
				t.Fatalf("处理函数读到的请求体变了: %q", logOnly.body)
			}
			got := logOnly.entries(t)
			if len(got) != 1 {
				t.Fatalf("应有且只有一条记录, 得到 %v", got)
			}
			e := got[0]
			if e["in"] != c.in || e["field"] != c.field || e["rule"] != c.rule || e["status"] != float64(200) || e["count"] != float64(1) || e["level"] != "WARN" {
				t.Errorf("记录不对: %v", e)
			}

			enforce := newHarness(t, contract.GatewayV2, ModeEnforce, nil)
			w := enforce.do(c.method, c.target, c.body)
			if w.Code != http.StatusBadRequest || enforce.calls != 0 {
				t.Fatalf("拦截时应回 400 且不走到处理函数: status=%d calls=%d", w.Code, enforce.calls)
			}
			var answer map[string]string
			_ = json.Unmarshal(w.Body.Bytes(), &answer)
			if answer["code"] != "invalid_argument" || answer["message"] != c.message {
				t.Errorf("回答不对: %v", answer)
			}
			for _, out := range []string{logOnly.logs.String(), enforce.logs.String(), w.Body.String()} {
				for _, value := range []string{"qwerty", "7654", "99999999999"} {
					if strings.Contains(out, value) {
						t.Errorf("写出了请求里的值 %s: %s", value, out)
					}
				}
			}
		})
	}
}

// 契约里写了 additionalProperties: false 的请求体, 多余字段拦得住; 字段名是请求里带来的, 不写出去。
func TestUnknownField(t *testing.T) {
	spec := []byte(`
openapi: 3.0.3
info: { title: t, version: "1" }
paths:
  /things:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              properties:
                name: { type: string, pattern: "^[a-z]+$" }
                parts:
                  type: array
                  items: { type: object, additionalProperties: false, properties: { size: { type: integer } } }
      responses: { "204": { description: ok } }
`)
	for _, c := range []struct{ body, field, rule, message string }{
		{`{"name":"a","qwerty":1}`, "", "unknownField", "请求体里有契约没有的字段"},
		{`{"parts":[{"size":1},{"qwerty":2}]}`, "parts[]", "unknownField", "字段 parts[] 里有契约没有的字段"},
		{`{"name":"7654"}`, "name", "pattern", "字段 name 格式不对"},
	} {
		h := newHarness(t, spec, ModeEnforce, nil)
		w := h.do("POST", "/things", c.body)
		got := h.entries(t)
		if w.Code != http.StatusBadRequest || len(got) != 1 || got[0]["field"] != c.field || got[0]["rule"] != c.rule {
			t.Fatalf("%s: status=%d 记录=%v", c.body, w.Code, got)
		}
		if !strings.Contains(w.Body.String(), c.message) {
			t.Errorf("%s: 说明不对: %s", c.body, w.Body)
		}
		if out := h.logs.String() + w.Body.String(); strings.Contains(out, "qwerty") || strings.Contains(out, "7654") {
			t.Errorf("写出了请求里的内容: %s", out)
		}
	}
	h := newHarness(t, spec, ModeEnforce, nil)
	if w := h.do("POST", "/things", `{"name":"a","parts":[{"size":1}]}`); w.Code != http.StatusOK {
		t.Fatalf("合契约的应放行: %d %s", w.Code, w.Body)
	}
}

// 一次请求里几处不合, 都记下来; 说明只写第一处。
func TestSeveralViolations(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeEnforce, nil)
	w := h.do("GET", "/api/v2/search?limit=999&domain=x", "")
	if got := h.entries(t); len(got) != 3 {
		t.Fatalf("应记 3 处 (q、domain、limit), 得到 %v", got)
	}
	if !strings.Contains(w.Body.String(), "参数 q 没有填") {
		t.Errorf("说明应是契约里排在最前的那一处: %s", w.Body)
	}
}

// 大请求体、长度未知的请求体只报第一处: 塞满坏元素时不为每个元素建一个错误。
func TestLargeBodyStopsAtFirstViolation(t *testing.T) {
	facets := func(n int) string { return `{"facets":[{}` + strings.Repeat(`,{}`, n-1) + `]}` }
	small := newHarness(t, contract.GatewayV2, ModeLog, nil)
	small.do("POST", "/api/v2/browse/movie/query", facets(20))
	if got := small.entries(t); len(got) != 3 { // 太多项 + 两个必填字段
		t.Errorf("小请求体应列出全部 3 处, 得到 %v", got)
	}
	large := newHarness(t, contract.GatewayV2, ModeLog, nil)
	body := facets(listAllMaxBody)
	if allocated := testing.AllocsPerRun(1, func() { large.do("POST", "/api/v2/browse/movie/query", body) }); allocated > listAllMaxBody*10 {
		t.Errorf("一次分配 %.0f 个对象, 应与元素数同一量级", allocated)
	}
	if got := large.entries(t); len(got) != 1 || got[0]["rule"] != "maxItems" {
		t.Errorf("大请求体应只报第一处, 得到 %v", got)
	}
	chunked := newHarness(t, contract.GatewayV2, ModeLog, nil)
	r := httptest.NewRequest("POST", "/api/v2/browse/movie/query", io.MultiReader(strings.NewReader(facets(20))))
	r.Header.Set("Content-Type", "application/json")
	chunked.handler.ServeHTTP(httptest.NewRecorder(), r)
	if got := chunked.entries(t); len(got) != 1 {
		t.Errorf("长度未知的应只报第一处, 得到 %v", got)
	}
}

// 合契约的请求、契约里没有的路由、契约由别处处理的方法: 原样放行, 不记。
func TestPassThrough(t *testing.T) {
	for _, mode := range []Mode{ModeLog, ModeEnforce} {
		h := newHarness(t, contract.GatewayV2, mode, nil)
		for _, target := range []string{"/api/v2/search?q=a", "/api/v2/nothing-here?limit=999", "/api/v2/me/favorites/anime"} {
			if w := h.do("GET", target, ""); w.Code != http.StatusOK {
				t.Errorf("%s %s 应放行, 得到 %d", mode, target, w.Code)
			}
		}
		// GET 有、POST 没有: 交给后面的路由回 405
		if w := h.do("POST", "/api/v2/search", `{}`); w.Code != http.StatusOK {
			t.Errorf("%s 方法不在契约里应放行, 得到 %d", mode, w.Code)
		}
		if got := h.entries(t); len(got) != 0 {
			t.Errorf("%s 不该有记录: %v", mode, got)
		}
	}
}

// 不替请求填默认值: 处理函数看到的网址参数与没有校验时一样。
func TestRequestUnchanged(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeLog, nil)
	h.do("GET", "/api/v2/search?q=%E7%A5%9E&types=movie,anime&unknown=1", "")
	if got := h.seen.URL.RawQuery; got != "q=%E7%A5%9E&types=movie,anime&unknown=1" {
		t.Errorf("查询参数被改了: %s", got)
	}
	r := httptest.NewRequest("POST", "/api/v2/me/collections", io.MultiReader(strings.NewReader(`{"name":"a"}`))) // 长度未知 (chunked)
	r.Header.Set("Content-Type", "application/json")
	h.handler.ServeHTTP(httptest.NewRecorder(), r)
	if h.seen.ContentLength != -1 || string(h.body) != `{"name":"a"}` {
		t.Errorf("请求被改了: ContentLength=%d body=%s", h.seen.ContentLength, h.body)
	}
}

// 记下处理函数实际的回答: 本来就会被拒绝的降一级, 与「改成拦截会多拦的」分开。
func TestRecordsActualStatus(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeLog, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	if w := h.do("GET", "/api/v2/detail/anime/0", ""); w.Code != http.StatusNotFound {
		t.Fatalf("回答被改了: %d", w.Code)
	}
	got := h.entries(t)
	if len(got) != 1 || got[0]["status"] != float64(404) || got[0]["level"] != "INFO" {
		t.Errorf("记录不对: %v", got)
	}
}

// 关掉时不包任何东西。
func TestOff(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeOff, nil)
	if w := h.do("GET", "/api/v2/search?limit=999", ""); w.Code != http.StatusOK || len(h.entries(t)) != 0 || h.Enabled() {
		t.Errorf("关掉后不该校验: %d %s", w.Code, h.logs)
	}
}

// 契约解析不了: 只记日志这一档照常服务并记 ERROR; 拦截这一档拒绝启动。
func TestBrokenContract(t *testing.T) {
	for _, broken := range []string{"{{{", "openapi: 3.0.3\ninfo: {title: t, version: '1'}\npaths:\n  /a/{id}:\n    get: {responses: {'200': {description: ok}}}\n"} {
		h := newHarness(t, []byte(broken), ModeLog, nil)
		if w := h.do("GET", "/api/v2/search?limit=999", ""); w.Code != http.StatusOK || h.Enabled() {
			t.Errorf("应照常处理: %d", w.Code)
		}
		if !strings.Contains(h.logs.String(), `"level":"ERROR"`) || !strings.Contains(h.logs.String(), "gateway.contract_check_unavailable") {
			t.Errorf("应记 ERROR: %s", h.logs)
		}
		if _, err := New([]byte(broken), ModeEnforce, nil, slog.New(slog.DiscardHandler)); err == nil {
			t.Error("拦截这一档应返回错误")
		}
	}
}

// 校验库自己出错 (panic): 请求照常处理, 请求体完整, 日志不带 panic 的内容。
func TestValidatorPanic(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeEnforce, nil)
	h.Checker.validate = &validator{all: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = r.Body.Read(make([]byte, 4))
		panic("secret-value")
	})}
	if w := h.do("POST", "/api/v2/me/collections", `{"name":"a"}`); w.Code != http.StatusOK || string(h.body) != `{"name":"a"}` {
		t.Errorf("应照常处理: %d %q", w.Code, h.body)
	}
	if out := h.logs.String(); !strings.Contains(out, "gateway.contract_check_failed") || strings.Contains(out, "secret-value") {
		t.Errorf("日志不对: %s", out)
	}
}

func TestMode(t *testing.T) {
	for _, ok := range []string{"off", "log", "enforce"} {
		var m Mode
		if err := m.UnmarshalText([]byte(ok)); err != nil || string(m) != ok {
			t.Errorf("%s: %v %v", ok, m, err)
		}
	}
	for _, bad := range []string{"", "Log", "true", "enforced", " log"} {
		var m Mode
		if err := m.UnmarshalText([]byte(bad)); err == nil {
			t.Errorf("%q 应报错", bad)
		}
	}
}
