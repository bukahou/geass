package gateway_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bukahou/geass/internal/gateway"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/keywordguard"
	"github.com/bukahou/geass/internal/gateway/middleware"
	gatewayv2 "github.com/bukahou/geass/internal/gateway/v2"
)

// keywordEntries 网关上带关键词的全部入口: v2 两个, v1 七个。
var keywordEntries = []struct{ name, method, path string }{
	{"v2 搜索", http.MethodGet, "/api/v2/search"},
	{"v2 后台作品", http.MethodGet, "/api/v2/admin/works"},
	{"v1 动漫", http.MethodPost, "/api/anime/query"},
	{"v1 剧集", http.MethodPost, "/api/drama/query"},
	{"v1 电影", http.MethodPost, "/api/movie/search"},
	{"v1 av", http.MethodPost, "/api/av/query"},
	{"v1 里番", http.MethodPost, "/api/uraanime/query"},
	{"v1 3D", http.MethodPost, "/api/threed/search"},
	{"v1 短剧", http.MethodPost, "/api/clip/search"},
}

// gatewayUnderTest 是接上假下游的 v1 + v2 路由, 外面套着与 cmd/gateway 相同的 CORS。
type gatewayUnderTest struct {
	http.Handler
	downstreamCalls atomic.Int32
}

const allowedOrigin = "https://web.example.com"

func newGatewayUnderTest(t *testing.T, guard *keywordguard.Guard) *gatewayUnderTest {
	t.Helper()
	g := &gatewayUnderTest{}
	downstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		g.downstreamCalls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	downstream.Config.Protocols = new(http.Protocols)
	downstream.Config.Protocols.SetUnencryptedHTTP2(true)
	downstream.Start()
	t.Cleanup(downstream.Close)

	media := client.NewMediaClients(downstream.URL)
	mux := http.NewServeMux()
	mux.Handle("/api/", gateway.NewBFFHandler(media, &client.UserClients{}, nil, nil, nil, nil, nil, guard, nil))
	mux.Handle("/api/v2/", gatewayv2.NewHandler(media, nil, nil, nil, nil, client.NewAdminClient(downstream.URL), nil, gateway.ErrorWriters(), guard, nil))
	g.Handler = middleware.NewCORS([]string{allowedOrigin})(mux)
	return g
}

// search 以某个用户向一个入口发一次带关键词的请求 (身份头由网关验签后注入, 这里直接给)。
func (g *gatewayUnderTest) search(t *testing.T, method, path, keyword string) (*httptest.ResponseRecorder, errorBody) {
	t.Helper()
	req := httptest.NewRequest(method, path+"?q="+url.QueryEscape(keyword), nil)
	if method == http.MethodPost {
		payload, err := json.Marshal(map[string]string{"keyword": keyword})
		if err != nil {
			t.Fatal(err)
		}
		req = httptest.NewRequest(method, path, strings.NewReader(string(payload)))
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set(middleware.MetadataKeyUserID, "01a0ffff-0000-7000-8000-00000000f001")
	req.Header.Set("Origin", allowedOrigin)
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, req)
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应体不是 JSON: %q", rec.Body.String())
	}
	return rec, body
}

type errorBody struct{ Code, Message string }

// 关键词超过上限: 每个入口都回 400、说清最多几个字, 且一次下游都不调。
// 阳性对照: 刚好到上限的照常走到下游。按字数而不是字节数: 用三字节一个的字测。
func Test关键词上限_每个入口都拦(t *testing.T) {
	gw := newGatewayUnderTest(t, keywordguard.NewGuard(1000, 1000))
	for _, entry := range keywordEntries {
		t.Run(entry.name, func(t *testing.T) {
			gw.downstreamCalls.Store(0)
			rec, body := gw.search(t, entry.method, entry.path, strings.Repeat("長", keywordguard.KeywordMaxLength+1))
			if rec.Code != http.StatusBadRequest || body.Code != "invalid_argument" || !strings.Contains(body.Message, strconv.Itoa(keywordguard.KeywordMaxLength)) {
				t.Errorf("超长应回 400 并说清最多 %d 个字, 实际 %d %+v", keywordguard.KeywordMaxLength, rec.Code, body)
			}
			if n := gw.downstreamCalls.Load(); n != 0 {
				t.Errorf("超长不应再调下游, 实际调了 %d 次", n)
			}

			gw.search(t, entry.method, entry.path, strings.Repeat("長", keywordguard.KeywordMaxLength))
			if gw.downstreamCalls.Load() == 0 {
				t.Error("刚好到上限的应走到下游, 实际没有调")
			}
		})
	}
}

// 搜得太频繁: 每个入口都回 429 + Retry-After + 固定的错误码, 且不再调下游; 浏览器读得到 Retry-After。
// 各入口的次数算在一起 (同一个守门件): 每个入口用一个新的网关, 先用别的入口把额度用光。
func Test搜索限流_每个入口都拦(t *testing.T) {
	for i, entry := range keywordEntries {
		t.Run(entry.name, func(t *testing.T) {
			gw := newGatewayUnderTest(t, keywordguard.NewGuard(1, 1)) // 一分钟一次
			other := keywordEntries[(i+1)%len(keywordEntries)]
			gw.search(t, other.method, other.path, "a")
			if gw.downstreamCalls.Load() == 0 {
				t.Fatal("对照: 第一次应走到下游")
			}
			gw.downstreamCalls.Store(0)
			rec, body := gw.search(t, entry.method, entry.path, "b")
			if rec.Code != http.StatusTooManyRequests || body.Code != "too_many_requests" || body.Message != "搜得太快了, 过几秒再试" {
				t.Errorf("应回 429 与固定的错误码, 实际 %d %+v", rec.Code, body)
			}
			if got := rec.Header().Get("Retry-After"); got != "60" {
				t.Errorf("Retry-After 应为 60, 实际 %q", got)
			}
			if got := rec.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(got, "Retry-After") {
				t.Errorf("跨域的网页要读得到 Retry-After, 实际放开的是 %q", got)
			}
			if n := gw.downstreamCalls.Load(); n != 0 {
				t.Errorf("被拦的不应再调下游, 实际调了 %d 次", n)
			}
		})
	}
}

// 跨域预检不计次; 不带关键词的列表也不计次。
func Test搜索限流_预检与普通浏览不计次(t *testing.T) {
	gw := newGatewayUnderTest(t, keywordguard.NewGuard(1, 1))
	for range 50 {
		preflight := httptest.NewRequest(http.MethodOptions, "/api/v2/search?q=a", nil)
		preflight.Header.Set("Origin", allowedOrigin)
		preflight.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, preflight)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("预检应为 204, 实际 %d", rec.Code)
		}
		if rec, _ := gw.search(t, http.MethodPost, "/api/anime/query", ""); rec.Code == http.StatusTooManyRequests {
			t.Fatal("不带关键词的列表不该被拦")
		}
	}
	if rec, _ := gw.search(t, http.MethodGet, "/api/v2/search", "a"); rec.Code == http.StatusTooManyRequests {
		t.Error("前面都不计次, 这一次应放行")
	}
	if rec, _ := gw.search(t, http.MethodGet, "/api/v2/search", "a"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("对照: 只允许 1 次, 第 2 次应为 429, 实际 %d", rec.Code)
	}
}

// 契约里能带关键词的接口 (查询参数叫 q, 或请求体的结构里有 keyword) 都说明了会回 429 (或统一的 default)。
// 阳性对照: keywordEntries 里的每一个都要扫得到, 且单独写了 429。
func Test搜索限流_契约写明429(t *testing.T) {
	documented := map[string]contractOperation{}
	for _, file := range []string{"../../api/openapi/gateway-v2.yaml", "../../api/openapi/gateway.yaml"} {
		for _, op := range readOperations(t, file) {
			if op.takesKeyword {
				documented[op.name] = op
				if !op.documents429 && !op.documentsDefault {
					t.Errorf("%s 能带关键词, 契约要写 429", op.name)
				}
			}
		}
	}
	for _, entry := range keywordEntries {
		name := strings.ToLower(entry.method) + " " + entry.path
		if op, found := documented[name]; !found || !op.documents429 {
			t.Errorf("%s 在契约里应有关键词参数与 429, 实际 %+v (扫描规则坏了, 或接口改名了)", name, op)
		}
	}
}

type contractOperation struct {
	name             string // "get /api/v2/search"
	takesKeyword     bool
	documents429     bool
	documentsDefault bool
}

// readOperations 逐行扫契约 (理由同 middleware 的可选登录契约测试: 不为测试引入 YAML 依赖, 缩进是固定的)。
func readOperations(t *testing.T, file string) []contractOperation {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	schemaStart := regexp.MustCompile(`^    (\w+):$`)
	keywordField := regexp.MustCompile(`^        keyword:`)
	schemasWithKeyword, schema := map[string]bool{}, ""
	for _, line := range lines {
		if m := schemaStart.FindStringSubmatch(line); m != nil {
			schema = m[1]
		} else if keywordField.MatchString(line) {
			schemasWithKeyword[schema] = true
		}
	}

	pathStart := regexp.MustCompile(`^  (/api/\S+):$`)
	methodStart := regexp.MustCompile(`^    (get|post|put|delete|patch):$`)
	queryKeyword := regexp.MustCompile(`^\s+- (\{ )?name: q\b`)
	schemaRef := regexp.MustCompile(`#/components/schemas/(\w+)`)
	var ops []contractOperation
	path := ""
	for _, line := range lines {
		if m := pathStart.FindStringSubmatch(line); m != nil {
			path = m[1]
			continue
		}
		if line == "components:" {
			path = ""
		}
		if path == "" {
			continue
		}
		if m := methodStart.FindStringSubmatch(line); m != nil {
			ops = append(ops, contractOperation{name: m[1] + " " + path})
			continue
		}
		if len(ops) == 0 {
			continue
		}
		op := &ops[len(ops)-1]
		if m := schemaRef.FindStringSubmatch(line); queryKeyword.MatchString(line) || (m != nil && schemasWithKeyword[m[1]]) {
			op.takesKeyword = true
		}
		if strings.HasPrefix(line, "        '429':") {
			op.documents429 = true
		}
		if strings.HasPrefix(line, "        default:") {
			op.documentsDefault = true
		}
	}
	return ops
}

// 契约里写的上限与网关真的执行的是同一个数: 两份契约里每个关键词参数都要写 maxLength 且相等。
//
// ⚠️ 行扫描 (理由同 middleware 的可选登录契约测试); 阳性对照 = 扫到的个数与入口个数相等。
func Test关键词上限_契约与网关一致(t *testing.T) {
	maxLength := regexp.MustCompile(`maxLength: (\d+)`)
	found := 0
	for file, param := range map[string]*regexp.Regexp{
		"../../api/openapi/gateway-v2.yaml": regexp.MustCompile(`^\s+- \{ name: q,.*type: string`),
		"../../api/openapi/gateway.yaml":    regexp.MustCompile(`^\s+keyword:\s+\{ type: string`),
	} {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		lines := bufio.NewScanner(f)
		for lines.Scan() {
			if !param.MatchString(lines.Text()) {
				continue
			}
			found++
			if m := maxLength.FindStringSubmatch(lines.Text()); m == nil || m[1] != strconv.Itoa(keywordguard.KeywordMaxLength) {
				t.Errorf("%s: 应写 maxLength: %d, 实际 %q", file, keywordguard.KeywordMaxLength, strings.TrimSpace(lines.Text()))
			}
		}
		if err := lines.Err(); err != nil {
			t.Fatal(err)
		}
	}
	// 后台作品的 q 不在内: 它的上限更短, 由后台服务给 (AdminShell.keywordMaxLength)
	if want := len(keywordEntries) - 1; found != want {
		t.Errorf("契约里应有 %d 个写了上限的关键词参数, 扫到 %d 个", want, found)
	}
}
