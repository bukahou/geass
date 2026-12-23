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
	"github.com/bukahou/geass/internal/gateway/shared"
	gatewayv2 "github.com/bukahou/geass/internal/gateway/v2"
)

// keywordEntries 网关上带关键词的全部入口: v2 一个, v1 七个。
var keywordEntries = []struct{ name, method, path string }{
	{"v2 搜索", http.MethodGet, "/api/v2/search"},
	{"v1 动漫", http.MethodPost, "/api/anime/query"},
	{"v1 剧集", http.MethodPost, "/api/drama/query"},
	{"v1 电影", http.MethodPost, "/api/movie/search"},
	{"v1 av", http.MethodPost, "/api/av/query"},
	{"v1 里番", http.MethodPost, "/api/uraanime/query"},
	{"v1 3D", http.MethodPost, "/api/threed/search"},
	{"v1 短剧", http.MethodPost, "/api/clip/search"},
}

// 关键词超过上限: 每个入口都回 400、说清最多几个字, 且一次下游都不调。
// 阳性对照: 刚好到上限的照常走到下游。按字数而不是字节数: 用三字节一个的字测。
func Test关键词上限_每个入口都拦(t *testing.T) {
	var downstreamCalls atomic.Int32
	media := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		downstreamCalls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	media.Config.Protocols = new(http.Protocols)
	media.Config.Protocols.SetUnencryptedHTTP2(true)
	media.Start()
	defer media.Close()

	clients := client.NewMediaClients(media.URL)
	v1 := gateway.NewBFFHandler(clients, &client.UserClients{}, nil, nil, nil, nil, nil, nil)
	v2 := gatewayv2.NewHandler(clients, nil, nil, nil, nil, nil, nil, gateway.ErrorWriters(), nil)
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", v2)
	mux.Handle("/api/", v1)

	send := func(method, path, keyword string) *httptest.ResponseRecorder {
		var req *http.Request
		if method == http.MethodGet {
			req = httptest.NewRequest(method, path+"?q="+url.QueryEscape(keyword), nil)
		} else {
			body, err := json.Marshal(map[string]string{"keyword": keyword})
			if err != nil {
				t.Fatal(err)
			}
			req = httptest.NewRequest(method, path, strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	for _, entry := range keywordEntries {
		t.Run(entry.name, func(t *testing.T) {
			downstreamCalls.Store(0)
			rec := send(entry.method, entry.path, strings.Repeat("長", shared.KeywordMaxLength+1))
			var body struct{ Code, Message string }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("错误体不是 JSON: %q", rec.Body.String())
			}
			if rec.Code != http.StatusBadRequest || body.Code != "invalid_argument" || !strings.Contains(body.Message, strconv.Itoa(shared.KeywordMaxLength)) {
				t.Errorf("超长应回 400 并说清最多 %d 个字, 实际 %d %+v", shared.KeywordMaxLength, rec.Code, body)
			}
			if n := downstreamCalls.Load(); n != 0 {
				t.Errorf("超长不应再调下游, 实际调了 %d 次", n)
			}

			send(entry.method, entry.path, strings.Repeat("長", shared.KeywordMaxLength))
			if downstreamCalls.Load() == 0 {
				t.Error("刚好到上限的应走到下游, 实际没有调")
			}
		})
	}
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
			if m := maxLength.FindStringSubmatch(lines.Text()); m == nil || m[1] != strconv.Itoa(shared.KeywordMaxLength) {
				t.Errorf("%s: 应写 maxLength: %d, 实际 %q", file, shared.KeywordMaxLength, strings.TrimSpace(lines.Text()))
			}
		}
		if err := lines.Err(); err != nil {
			t.Fatal(err)
		}
	}
	if found != len(keywordEntries) {
		t.Errorf("契约里应有 %d 个关键词参数, 扫到 %d 个", len(keywordEntries), found)
	}
}
