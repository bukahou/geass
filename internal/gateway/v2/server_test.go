package v2

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
)

// stubErrWriter 记下 handler 抛出的错误 —— 生产里这两个函数是 v1 的错误分层。
type stubErrWriter struct{ last error }

func (s *stubErrWriter) WriteError(w http.ResponseWriter, _ *http.Request, err error) {
	s.last = err
	w.WriteHeader(http.StatusInternalServerError)
}
func (s *stubErrWriter) WriteBindError(w http.ResponseWriter, _ *http.Request, err error) {
	s.last = err
	w.WriteHeader(http.StatusBadRequest)
}

// ⭐ 走【完整 HTTP 栈】证明成人门禁真的在请求路径上, 而不只是一个能单测的函数。
//
// ⚠️ 用例选 by-facet 是因为它是唯一一个前缀门禁够不着的成人入口;
// 无权时它在触碰下游之前就返回, 所以 media 传 nil 也不会崩 ——
// 一旦有人把门禁挪到取数之后, 这个测试会以 nil panic 的形式炸掉, 而不是静默通过。
func Test成人门禁_经完整HTTP栈生效(t *testing.T) {
	ew := &stubErrWriter{}
	h := NewHandler(nil, nil, nil, nil, nil, nil, ew, nil)

	req := httptest.NewRequest(http.MethodGet,
		"/api/v2/browse/by-facet?mediaType=av&field=tag&value=1", nil)
	req.Header.Set("X-User-Id", "u1") // 已登录, 但没有 content:adult
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if ew.last == nil {
		t.Fatalf("期望被门禁拒绝, 实际直接返回 %d", rec.Code)
	}
	if got := connect.CodeOf(ew.last); got != connect.CodePermissionDenied {
		t.Fatalf("期望 permission_denied, 实际 %s (%v)", got, ew.last)
	}
}

// 对照: 同一个栈上, 非成人类型不会被门禁拦下 (走到参数校验才被拒)。
func Test非成人类型_不被门禁拦(t *testing.T) {
	ew := &stubErrWriter{}
	h := NewHandler(nil, nil, nil, nil, nil, nil, ew, nil)

	req := httptest.NewRequest(http.MethodGet,
		"/api/v2/browse/by-facet?mediaType=anime&field=actress&value=x", nil)
	req.Header.Set("X-User-Id", "u1")
	h.ServeHTTP(httptest.NewRecorder(), req)

	if got := connect.CodeOf(ew.last); got != connect.CodeInvalidArgument {
		t.Fatalf("期望 invalid_argument, 实际 %s (%v)", got, ew.last)
	}
}

// v2 路由表之外的路径必须 404 —— ⛔ 不能被某个前缀 handler 顺手吃掉。
func Test未知路径_404(t *testing.T) {
	h := NewHandler(nil, nil, nil, nil, nil, nil, &stubErrWriter{}, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v2/browse/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("期望 404, 实际 %d", rec.Code)
	}
}

// 给服务端 span 命名用的路由查询 (pkg/server.RecordRoute) 走的就是这张路由表:
// 带编号的路径查得到完整的路径模板, 表外路径查不到 (span 名只用方法)。
func Test路由表_可按请求查出路径模板(t *testing.T) {
	h := NewHandler(nil, nil, nil, nil, nil, nil, &stubErrWriter{}, nil)
	for path, want := range map[string]string{
		"/api/v2/browse/movie/30023/related":  "GET /api/v2/browse/movie/{id}/related",
		"/api/v2/browse/movie/150001/related": "GET /api/v2/browse/movie/{id}/related",
		"/api/v2/browse/nope":                 "",
	} {
		if _, got := h.Handler(httptest.NewRequest(http.MethodGet, path, nil)); got != want {
			t.Errorf("%s: 模板应为 %q, 实际 %q", path, want, got)
		}
	}
}
