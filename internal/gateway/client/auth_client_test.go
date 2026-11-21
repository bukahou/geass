package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/auth/v1/authv1connect"
)

// stubAuth 的 Verify 固定返回给定错误。
type stubAuth struct {
	authv1connect.UnimplementedAuthServiceHandler
	err error
}

func (s stubAuth) Verify(context.Context, *connect.Request[authv1.VerifyRequest]) (*connect.Response[authv1.VerifyResponse], error) {
	return nil, s.err
}

func unauthenticated(msg string, reason authv1.VerifyFailure_Reason) error {
	e := connect.NewError(connect.CodeUnauthenticated, errors.New(msg))
	if reason != authv1.VerifyFailure_REASON_UNSPECIFIED {
		d, _ := connect.NewErrorDetail(&authv1.VerifyFailure{Reason: reason})
		e.AddDetail(d)
	}
	return e
}

// 过期 / 无效按 auth 附带的结构化原因区分; 文案说什么都不影响判断 (G1)。
func TestVerify_按结构化原因区分过期与无效(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want error
	}{
		"detail=过期":       {unauthenticated("token 已过期", authv1.VerifyFailure_REASON_EXPIRED), ErrTokenExpired},
		"detail=过期, 文案无关": {unauthenticated("whatever", authv1.VerifyFailure_REASON_EXPIRED), ErrTokenExpired},
		"detail=无效":       {unauthenticated("token 无效", authv1.VerifyFailure_REASON_INVALID), ErrTokenInvalid},
		// 文案写着「过期」但没有结构化原因: 不据文案判断
		"只有文案说过期": {unauthenticated("token 已过期", authv1.VerifyFailure_REASON_UNSPECIFIED), ErrTokenInvalid},
	} {
		mux := http.NewServeMux()
		mux.Handle(authv1connect.NewAuthServiceHandler(stubAuth{err: tc.err}))
		// 网关的 HTTP 客户端走 h2c (明文 HTTP/2), 测试服务器也要开
		srv := httptest.NewUnstartedServer(mux)
		srv.Config.Protocols = new(http.Protocols)
		srv.Config.Protocols.SetHTTP1(true)
		srv.Config.Protocols.SetUnencryptedHTTP2(true)
		srv.Start()
		_, err := NewAuthClient(srv.URL).Verify(context.Background(), "t")
		srv.Close()
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: 应得 %v, 实际 %v", name, tc.want, err)
		}
	}
}
