package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/auth/v1/authv1connect"
)

type recordingAuth struct {
	authv1connect.UnimplementedAuthServiceHandler
	requests []*authv1.SignRequest
}

func (r *recordingAuth) Sign(_ context.Context, req *connect.Request[authv1.SignRequest]) (*connect.Response[authv1.SignResponse], error) {
	r.requests = append(r.requests, req.Msg)
	return connect.NewResponse(&authv1.SignResponse{Token: "t"}), nil
}

func newRecordingAuth(t *testing.T) (*recordingAuth, AuthClient) {
	t.Helper()
	auth := &recordingAuth{}
	mux := http.NewServeMux()
	mux.Handle(authv1connect.NewAuthServiceHandler(auth))
	// 客户端走 h2c (明文 HTTP/2), 测试服务器也要开
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return auth, NewAuthClient(srv.URL)
}

// 内容与有效期原样交给 auth。
func TestSign_内容与有效期(t *testing.T) {
	auth, client := newRecordingAuth(t)
	claims := &authv1.AccessClaims{UserId: "u1", Username: "tester", SessionId: "42"}
	issuedAt := time.Unix(1_800_000_000, 0)
	if _, err := client.Sign(context.Background(), SignInput{Claims: claims, TTL: 15 * time.Minute, IssuedAt: issuedAt}); err != nil {
		t.Fatal(err)
	}
	if len(auth.requests) != 1 {
		t.Fatalf("应发一次请求, 实际 %d", len(auth.requests))
	}
	req := auth.requests[0]
	if !proto.Equal(req.GetAccessClaims(), claims) {
		t.Errorf("access_claims 不对: %v", req.GetAccessClaims())
	}
	if req.GetTtlSeconds() != 900 {
		t.Errorf("有效期应是 900 秒, 实际 %d", req.GetTtlSeconds())
	}
	if !req.GetIssuedAt().AsTime().Equal(issuedAt) {
		t.Errorf("签发时刻应是 %v, 实际 %v", issuedAt, req.GetIssuedAt())
	}

	// 没给签发时刻: 不带这个字段 (= 现在), ⛔ 不能带成公元元年
	if _, err := client.Sign(context.Background(), SignInput{Claims: claims, TTL: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if got := auth.requests[1].GetIssuedAt(); got != nil {
		t.Errorf("没给签发时刻却带了 %v", got)
	}
}

// 缺用户或会话时在本端就报错, 不发请求。
func TestSign_缺必填的不发请求(t *testing.T) {
	auth, client := newRecordingAuth(t)
	for name, claims := range map[string]*authv1.AccessClaims{
		"没有用户": {Username: "x", SessionId: "42"},
		"没有会话": {UserId: "u1", Username: "x"},
	} {
		if _, err := client.Sign(context.Background(), SignInput{Claims: claims, TTL: time.Minute}); err == nil {
			t.Errorf("%s: 应报错", name)
		}
	}
	if len(auth.requests) != 0 {
		t.Errorf("不该发出请求, 实际 %d 次", len(auth.requests))
	}
}
