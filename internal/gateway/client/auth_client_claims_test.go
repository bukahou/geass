package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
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

func TestVerify_读出内容与签发时间(t *testing.T) {
	const iat = 1_700_000_000
	got := verifyAgainst(t, &authv1.VerifyResponse{
		IssuedAt:     &timestamppb.Timestamp{Seconds: iat},
		AccessClaims: &authv1.AccessClaims{UserId: "u1", Username: "tester", SessionId: "42"},
	})
	if got.Claims.GetUserId() != "u1" || got.Claims.GetUsername() != "tester" || got.Claims.GetSessionId() != "42" {
		t.Errorf("内容不对 %v", got.Claims)
	}
	if !got.IssuedAt.Equal(time.Unix(iat, 0)) {
		t.Errorf("签发时间应是 %v, 实际 %v", time.Unix(iat, 0), got.IssuedAt)
	}
}

// 响应里整个没有内容: 当成各项都是空的 (门禁据此拒绝), ⛔ 不能崩。
func TestVerify_没有内容是空的(t *testing.T) {
	got := verifyAgainst(t, &authv1.VerifyResponse{IssuedAt: &timestamppb.Timestamp{Seconds: 1}})
	if got.Claims.GetUserId() != "" || got.Claims.GetSessionId() != "" {
		t.Errorf("应是空的, 实际 %v", got.Claims)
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
