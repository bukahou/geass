package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/auth/v1/authv1connect"
)

// passingAuth 的 Verify 固定返回给定结果。
type passingAuth struct {
	authv1connect.UnimplementedAuthServiceHandler
	resp *authv1.VerifyResponse
}

func (p passingAuth) Verify(context.Context, *connect.Request[authv1.VerifyRequest]) (*connect.Response[authv1.VerifyResponse], error) {
	return connect.NewResponse(p.resp), nil
}

// auth 与网关先后换新: 旧 auth 只给旧格式, 新 auth 两份都给, 以后只给新格式 —— 读出来都一样。
func TestVerify_新旧auth读出同样的内容(t *testing.T) {
	const iat = 1_700_000_000
	legacy, err := structpb.NewStruct(map[string]any{
		"userId": "u1", "username": "tester", "sid": "42", "iss": "geass-auth", "iat": float64(iat), "exp": float64(iat + 900),
	})
	if err != nil {
		t.Fatal(err)
	}
	typed := &authv1.AccessClaims{UserId: "u1", Username: "tester", SessionId: "42"}
	issuedAt := &timestamppb.Timestamp{Seconds: iat}

	for name, resp := range map[string]*authv1.VerifyResponse{
		"旧 auth": {Claims: legacy, IssuedAt: issuedAt},
		"两份都给":   {Claims: legacy, IssuedAt: issuedAt, AccessClaims: typed},
		"只给新格式":  {IssuedAt: issuedAt, AccessClaims: typed},
	} {
		got := verifyAgainst(t, resp)
		if got.Claims.GetUserId() != "u1" || got.Claims.GetUsername() != "tester" || got.Claims.GetSessionId() != "42" {
			t.Errorf("%s: 内容不对 %v", name, got.Claims)
		}
		if !got.IssuedAt.Equal(time.Unix(iat, 0)) {
			t.Errorf("%s: 签发时间应是 %v, 实际 %v", name, time.Unix(iat, 0), got.IssuedAt)
		}
	}
}

// 没有签发时间 = 零值 (早于任何吊销时间), ⛔ 不是现在。
func TestVerify_没有签发时间是零值(t *testing.T) {
	got := verifyAgainst(t, &authv1.VerifyResponse{AccessClaims: &authv1.AccessClaims{UserId: "u1"}})
	if !got.IssuedAt.IsZero() {
		t.Errorf("应是零值, 实际 %v", got.IssuedAt)
	}
}

func verifyAgainst(t *testing.T, resp *authv1.VerifyResponse) *VerifyResult {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(authv1connect.NewAuthServiceHandler(passingAuth{resp: resp}))
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	defer srv.Close()
	got, err := NewAuthClient(srv.URL).Verify(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	return got
}
