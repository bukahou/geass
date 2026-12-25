package contractcheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contract "github.com/bukahou/geass/api/openapi"
)

// brokenBody 先给出 data, 再返回 err (客户端中途断开)。
type brokenBody struct {
	data io.Reader
	err  error
}

func (b *brokenBody) Read(p []byte) (int, error) {
	n, err := b.data.Read(p)
	if err == io.EOF {
		return n, b.err
	}
	return n, err
}

func (b *brokenBody) Close() error { return nil }

// 处理函数读到的请求体与没有校验时一样: 大的、空的、不是 JSON 的、没写类型的、超过上限的、中途断开的。
// 每种都拿「不校验」跑一遍作对照, 比读到的字节与读完时的错误。
func TestBodyReachesHandler(t *testing.T) {
	const limit = 1 << 20
	const target = "/api/v2/me/collections"
	cut := errors.New("连接断了")
	big := `{"name":"a","rest":"` + strings.Repeat("x", 600<<10) + `"}`
	over := `{"name":"a"}` + strings.Repeat(" ", limit)
	for _, c := range []struct {
		name, contentType string
		body              func() io.Reader
		rule              string // 应记下的那一条; 空 = 不记
	}{
		{"小", "application/json", func() io.Reader { return strings.NewReader(`{"name":"a"}`) }, ""},
		{"带字符集的类型", "application/json; charset=utf-8", func() io.Reader { return strings.NewReader(`{"name":"a"}`) }, ""},
		{"600 KB", "application/json", func() io.Reader { return strings.NewReader(big) }, ""},
		{"空", "application/json", func() io.Reader { return strings.NewReader("") }, "required"},
		{"不是 JSON", "text/plain", func() io.Reader { return strings.NewReader("a=1&b=2") }, "contentType"},
		{"没写类型", "", func() io.Reader { return strings.NewReader(`{"name":"a"}`) }, "contentType"},
		{"JSON 后面还有东西", "application/json", func() io.Reader { return strings.NewReader(`{"name":"a"} 尾巴`) }, ""}, // 处理函数也只解码第一个值,
		{"超过上限", "application/json", func() io.Reader { return strings.NewReader(over) }, ""},
		{"中途断开", "application/json", func() io.Reader { return &brokenBody{strings.NewReader(`{"name":`), cut} }, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := func(mode Mode) (*harness, []byte, error) {
				h := newHarness(t, contract.GatewayV2, mode, nil)
				r := httptest.NewRequest(http.MethodPost, target, c.body())
				if c.contentType != "" {
					r.Header.Set("Content-Type", c.contentType)
				}
				w := httptest.NewRecorder()
				r.Body = http.MaxBytesReader(w, r.Body, limit)
				h.handler.ServeHTTP(w, r)
				if h.calls != 1 {
					t.Fatalf("%s 应走到处理函数", mode)
				}
				return h, h.body, h.bodyErr
			}
			_, wantBody, wantErr := run(ModeOff)
			h, gotBody, gotErr := run(ModeLog)
			if !bytes.Equal(gotBody, wantBody) {
				t.Errorf("请求体变了: %d 字节, 应为 %d 字节", len(gotBody), len(wantBody))
			}
			if (gotErr == nil) != (wantErr == nil) || (wantErr != nil && gotErr.Error() != wantErr.Error()) {
				t.Errorf("读完时的错误变了: %v, 应为 %v", gotErr, wantErr)
			}
			var rule string
			if got := h.entries(t); len(got) > 0 {
				rule, _ = got[0]["rule"].(string)
			}
			if rule != c.rule {
				t.Errorf("记下的是 %q, 应为 %q", rule, c.rule)
			}
		})
	}
	// 阳性对照: 上面的「超过上限」真的读到了上限的错误
	var tooLarge *http.MaxBytesError
	h := newHarness(t, contract.GatewayV2, ModeLog, nil)
	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(over))
	r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, limit)
	h.handler.ServeHTTP(httptest.NewRecorder(), r)
	if !errors.As(h.bodyErr, &tooLarge) || len(h.body) != limit {
		t.Errorf("应在读到上限时得到 MaxBytesError, 得到 %d 字节, %v", len(h.body), h.bodyErr)
	}
}

// 契约里没写请求体的接口, 校验不去读它 (处理函数也不读): 不为没人要的数据占内存。
func TestBodyNotReadWhenNotInContract(t *testing.T) {
	read := 0
	source := &countingBody{reads: &read}
	checker := newHarness(t, contract.GatewayV2, ModeLog, nil).Checker
	r := httptest.NewRequest(http.MethodDelete, "/api/v2/me/favorites/anime/0", nil)
	r.Body = source
	checker.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Body != io.ReadCloser(source) {
			t.Error("没读过的请求体应原样交出去")
		}
	})).ServeHTTP(httptest.NewRecorder(), r)
	if read != 0 {
		t.Errorf("读了 %d 次", read)
	}
}

type countingBody struct{ reads *int }

func (b *countingBody) Read([]byte) (int, error) { *b.reads++; return 0, io.EOF }
func (b *countingBody) Close() error             { return nil }

// 请求体只解码出第一个值就返回的处理函数 (生成代码就是这样), 两种读法拿到的一样。
func TestPartialReader(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeLog, nil)
	var got struct{ Name string }
	handler := h.Checker.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v2/me/collections", strings.NewReader(`{"name":"a"}`))
	r.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), r)
	if got.Name != "a" {
		t.Errorf("得到 %q", got.Name)
	}
}

// 大请求体同时最多校验 maxLargeChecks 个 (内存), 小的不排队; 都照常走到处理函数, 请求体完整。
func TestLargeBodiesTakeTurns(t *testing.T) {
	for _, c := range []struct {
		name     string
		size     int
		want     func(peak int32) bool
		describe string
	}{
		{"大", largeBody + 1, func(p int32) bool { return p <= maxLargeChecks }, "不超过上限"},
		{"小", 100, func(p int32) bool { return p > maxLargeChecks }, "不排队"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, contract.GatewayV2, ModeLog, nil)
			var now, peak, served atomic.Int32
			slow := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				_, _ = io.ReadAll(r.Body)
				peak.Store(max(peak.Load(), now.Add(1)))
				time.Sleep(20 * time.Millisecond)
				now.Add(-1)
			})
			h.Checker.validate = &validator{all: slow, first: slow}
			handler := h.Checker.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if body, err := io.ReadAll(r.Body); err == nil && len(body) == c.size {
					served.Add(1)
				}
			}))
			var wg sync.WaitGroup
			for range 12 {
				wg.Go(func() {
					r := httptest.NewRequest(http.MethodPost, "/api/v2/me/collections", strings.NewReader(strings.Repeat("x", c.size)))
					handler.ServeHTTP(httptest.NewRecorder(), r)
				})
			}
			wg.Wait()
			if !c.want(peak.Load()) || served.Load() != 12 {
				t.Errorf("同时校验 %d 个 (应%s), 送到处理函数 %d 个", peak.Load(), c.describe, served.Load())
			}
			if len(h.Checker.largeSlots) != 0 {
				t.Error("名额没还回来")
			}
		})
	}
}

// 等名额时请求已经断开: 不再等。
func TestLargeBodyStopsWaitingWhenGone(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeLog, nil)
	for range maxLargeChecks {
		h.Checker.largeSlots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodPost, "/api/v2/me/collections", strings.NewReader(strings.Repeat("x", largeBody+1))).WithContext(ctx)
	h.handler.ServeHTTP(httptest.NewRecorder(), r)
	if h.calls != 1 || len(h.Checker.largeSlots) != maxLargeChecks {
		t.Errorf("应照常走到处理函数且不动别人的名额: calls=%d 名额=%d", h.calls, len(h.Checker.largeSlots))
	}
}
