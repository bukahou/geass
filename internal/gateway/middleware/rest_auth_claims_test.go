package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/gateway/client"
)

const claimsTestUser = "01a06f96-1dd6-7702-80d3-b4df65d278bc"

// fixedAuth 让每张令牌都通过验签, 并交出给定的内容。
type fixedAuth client.VerifyResult

func (f fixedAuth) Verify(context.Context, string) (*client.VerifyResult, error) {
	r := client.VerifyResult(f)
	return &r, nil
}

func serveWithClaims(t *testing.T, result client.VerifyResult) (rec *httptest.ResponseRecorder, downstream http.Header) {
	t.Helper()
	epochs := stubRevocationStore{epochs: map[string]time.Time{claimsTestUser: time.Unix(1_700_000_000, 0)}}
	mw := NewRESTAuth(fixedAuth(result), stubPerms{}, nil, nil, nil, nil, nil,
		WithRevocationChecker(localaccount.NewRevocationChecker(epochs)))
	req := httptest.NewRequest(http.MethodGet, "/api/v2/me/history", nil)
	req.Header.Set(AuthHeaderName, BearerPrefix+"any")
	rec = httptest.NewRecorder()
	mw.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { downstream = r.Header.Clone() })).ServeHTTP(rec, req)
	return rec, downstream
}

// 令牌的内容缺了哪一项, 对外各是什么响应 (状态码 / 正文 / X-Token-Expired), 逐字节核对。
func TestRESTAuth_令牌内容缺项(t *testing.T) {
	after := time.Unix(1_700_000_000, 0) // 与吊销时间同一秒 = 还有效
	full := &authv1.AccessClaims{UserId: claimsTestUser, Username: "u1", SessionId: "42"}

	for name, tc := range map[string]struct {
		result  client.VerifyResult
		status  int
		body    string
		expired string
	}{
		"齐全": {client.VerifyResult{Claims: full, IssuedAt: after}, http.StatusOK, "", ""},
		"没有会话 (照常放行)": {client.VerifyResult{
			Claims: &authv1.AccessClaims{UserId: claimsTestUser, Username: "u1"}, IssuedAt: after}, http.StatusOK, "", ""},
		"没有用户": {client.VerifyResult{Claims: &authv1.AccessClaims{Username: "u1", SessionId: "42"}, IssuedAt: after},
			http.StatusUnauthorized, `{"code":"unauthenticated","message":"token 缺少用户标识"}`, ""},
		"没有内容": {client.VerifyResult{IssuedAt: after},
			http.StatusUnauthorized, `{"code":"unauthenticated","message":"token 缺少用户标识"}`, ""},
		"没有签发时间 (算作已吊销)": {client.VerifyResult{Claims: full},
			http.StatusUnauthorized, `{"code":"unauthenticated","message":"token 已失效, 请重新登录"}`, "true"},
		"早于吊销一秒": {client.VerifyResult{Claims: full, IssuedAt: after.Add(-time.Second)},
			http.StatusUnauthorized, `{"code":"unauthenticated","message":"token 已失效, 请重新登录"}`, "true"},
	} {
		rec, downstream := serveWithClaims(t, tc.result)
		if rec.Code != tc.status || rec.Body.String() != tc.body || rec.Header().Get("X-Token-Expired") != tc.expired {
			t.Errorf("%s: 应是 %d %q expired=%q, 实际 %d %q expired=%q", name,
				tc.status, tc.body, tc.expired, rec.Code, rec.Body.String(), rec.Header().Get("X-Token-Expired"))
		}
		if (tc.status == http.StatusOK) != (downstream != nil) {
			t.Errorf("%s: 到达下游=%v", name, downstream != nil)
		}
		if tc.status != http.StatusOK {
			continue
		}
		_, hasSession := downstream[http.CanonicalHeaderKey(MetadataKeySessionID)]
		if want := tc.result.Claims.GetSessionId(); downstream.Get(MetadataKeySessionID) != want || hasSession != (want != "") {
			t.Errorf("%s: 会话头应是 %q (没有就不带), 实际 %q 带=%v", name, want, downstream.Get(MetadataKeySessionID), hasSession)
		}
		if downstream.Get(MetadataKeyUserID) != claimsTestUser || downstream.Get(MetadataKeyUsername) != "u1" {
			t.Errorf("%s: 身份头不对: %q %q", name, downstream.Get(MetadataKeyUserID), downstream.Get(MetadataKeyUsername))
		}
	}
}
