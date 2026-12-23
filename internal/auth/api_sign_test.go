package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/structpb"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/auth/jwt"
)

const (
	signTestSecret = "test-secret-at-least-32-bytes-long!!"
	signTestUser   = "00000000-0000-0000-0000-000000000001"
)

func newSignTestAPI(t *testing.T) *API {
	t.Helper()
	codec, err := jwt.NewCodec(signTestSecret, "geass-auth")
	if err != nil {
		t.Fatal(err)
	}
	return NewAPI(NewService(codec))
}

// handSignedToken 照 JWT 的定义自己拼一张令牌 (不经过本仓与 JWT 库的编码)。
// ⭐ 载荷写死成字面量: 键名、键的顺序、数字的写法变了一个字节, 已经发出去的令牌与新签的就不是同一种东西。
func handSignedToken(payload string) string {
	b64 := base64.RawURLEncoding.EncodeToString
	signing := b64([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + b64([]byte(payload))
	mac := hmac.New(sha256.New, []byte(signTestSecret))
	mac.Write([]byte(signing))
	return signing + "." + b64(mac.Sum(nil))
}

func legacyClaims(t *testing.T, claims map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(claims)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// 三种请求 (新格式 / 旧格式 / 两份都有) 签出的令牌逐字节相同, 都等于照定义手拼的那一张。
func TestSign_令牌逐字节不变(t *testing.T) {
	api := newSignTestAPI(t)
	typed := &authv1.AccessClaims{UserId: signTestUser, Username: "te<st>er", SessionId: "42"}
	legacy := legacyClaims(t, map[string]any{"userId": signTestUser, "username": "te<st>er", "sid": "42"})

	for name, req := range map[string]*authv1.SignRequest{
		"新格式":  {TtlSeconds: 900, AccessClaims: typed},
		"旧格式":  {TtlSeconds: 900, Claims: legacy},
		"两份都有": {TtlSeconds: 900, AccessClaims: typed, Claims: legacy},
	} {
		resp, err := api.Sign(context.Background(), connect.NewRequest(req))
		if err != nil {
			t.Errorf("%s: 应签发成功: %v", name, err)
			continue
		}
		iat, exp := resp.Msg.GetIssuedAt().GetSeconds(), resp.Msg.GetExpiresAt().GetSeconds()
		if exp-iat != 900 {
			t.Errorf("%s: 有效期应是 900 秒, 实际 %d", name, exp-iat)
		}
		want := handSignedToken(fmt.Sprintf(
			`{"exp":%d,"iat":%d,"iss":"geass-auth","sid":"42","userId":"%s","username":"te\u003cst\u003eer"}`, exp, iat, signTestUser))
		if resp.Msg.GetToken() != want {
			t.Errorf("%s: 令牌与手拼的不同\n实际 %s\n期望 %s", name, resp.Msg.GetToken(), want)
		}
	}
}

// 少了用户、会话或有效期的不签 (invalid_argument); 阳性对照: 登录名为空照签。
func TestSign_缺必填的不签(t *testing.T) {
	api := newSignTestAPI(t)
	for name, tc := range map[string]struct {
		req  *authv1.SignRequest
		want connect.Code
	}{
		"什么都没有": {&authv1.SignRequest{TtlSeconds: 900}, connect.CodeInvalidArgument},
		"没有用户":  {&authv1.SignRequest{TtlSeconds: 900, AccessClaims: &authv1.AccessClaims{SessionId: "42"}}, connect.CodeInvalidArgument},
		"没有会话":  {&authv1.SignRequest{TtlSeconds: 900, AccessClaims: &authv1.AccessClaims{UserId: signTestUser}}, connect.CodeInvalidArgument},
		"旧格式没有用户": {&authv1.SignRequest{TtlSeconds: 900,
			Claims: legacyClaims(t, map[string]any{"sid": "42"})}, connect.CodeInvalidArgument},
		"没有有效期": {&authv1.SignRequest{AccessClaims: &authv1.AccessClaims{UserId: signTestUser, SessionId: "42"}}, connect.CodeInvalidArgument},
		"负的有效期": {&authv1.SignRequest{TtlSeconds: -1, AccessClaims: &authv1.AccessClaims{UserId: signTestUser, SessionId: "42"}}, connect.CodeInvalidArgument},
		"登录名为空": {&authv1.SignRequest{TtlSeconds: 900, AccessClaims: &authv1.AccessClaims{UserId: signTestUser, SessionId: "42"}}, 0},
	} {
		_, err := api.Sign(context.Background(), connect.NewRequest(tc.req))
		if tc.want == 0 {
			if err != nil {
				t.Errorf("%s: 应签发成功: %v", name, err)
			}
			continue
		}
		if err == nil || connect.CodeOf(err) != tc.want {
			t.Errorf("%s: 应拒绝 (%v), 实际 %v", name, tc.want, err)
		}
	}
}

// 验签把同一份内容按新旧两种格式都交出去: 还没换新的验签方读旧的那份, 其中 iat / exp 仍是数字。
func TestVerify_新旧两种格式都带(t *testing.T) {
	api := newSignTestAPI(t)
	iat := time.Now().Add(-time.Minute).Unix()
	exp := iat + 900
	token := handSignedToken(fmt.Sprintf(
		`{"exp":%d,"iat":%d,"iss":"geass-auth","sid":"42","userId":"%s","username":"tester"}`, exp, iat, signTestUser))

	resp, err := api.Verify(context.Background(), connect.NewRequest(&authv1.VerifyRequest{Token: token}))
	if err != nil {
		t.Fatalf("手拼的令牌 (= 已经发出去的那种) 应通过: %v", err)
	}
	if c := resp.Msg.GetAccessClaims(); c.GetUserId() != signTestUser || c.GetUsername() != "tester" || c.GetSessionId() != "42" {
		t.Errorf("access_claims 不对: %v", c)
	}
	if got := resp.Msg.GetIssuedAt(); got.GetSeconds() != iat || got.GetNanos() != 0 {
		t.Errorf("issued_at 应是整秒 %d, 实际 %v", iat, got)
	}
	if got := resp.Msg.GetExpiresAt(); got.GetSeconds() != exp || got.GetNanos() != 0 {
		t.Errorf("expires_at 应是整秒 %d, 实际 %v", exp, got)
	}
	old := resp.Msg.GetClaims().AsMap()
	for key, want := range map[string]any{
		"userId": signTestUser, "username": "tester", "sid": "42", "iss": "geass-auth",
		"iat": float64(iat), "exp": float64(exp),
	} {
		if old[key] != want {
			t.Errorf("旧格式的 %s 应是 %v, 实际 %v", key, want, old[key])
		}
	}
}

// 签名对但内容缺字段: 仍算通过, 缺的是空值, 由验签方决定怎么拒绝 (它对外的提示与「无效」不同)。
func TestVerify_内容缺字段时交出空值(t *testing.T) {
	api := newSignTestAPI(t)
	exp := time.Now().Add(time.Hour).Unix()
	for name, payload := range map[string]string{
		"没有用户":   fmt.Sprintf(`{"exp":%d,"iat":%d,"iss":"geass-auth","sid":"42","username":"tester"}`, exp, exp-900),
		"用户是数字":  fmt.Sprintf(`{"exp":%d,"iat":%d,"iss":"geass-auth","sid":"42","userId":7,"username":"tester"}`, exp, exp-900),
		"键名大小写错": fmt.Sprintf(`{"exp":%d,"iat":%d,"iss":"geass-auth","sid":"42","userID":"x","username":"tester"}`, exp, exp-900),
	} {
		resp, err := api.Verify(context.Background(), connect.NewRequest(&authv1.VerifyRequest{Token: handSignedToken(payload)}))
		if err != nil {
			t.Errorf("%s: 应通过验签: %v", name, err)
			continue
		}
		c := resp.Msg.GetAccessClaims()
		if c == nil || c.GetUserId() != "" || c.GetSessionId() != "42" {
			t.Errorf("%s: 应交出空的 user_id 与原样的 session_id, 实际 %v", name, c)
		}
	}

	// 没有 iat: 时间不带, ⛔ 不能补成现在 (那会绕过吊销)
	noIAT := handSignedToken(fmt.Sprintf(`{"exp":%d,"iss":"geass-auth","sid":"42","userId":"%s"}`, exp, signTestUser))
	resp, err := api.Verify(context.Background(), connect.NewRequest(&authv1.VerifyRequest{Token: noIAT}))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Msg.GetIssuedAt() != nil {
		t.Errorf("没有 iat 时 issued_at 应不带, 实际 %v", resp.Msg.GetIssuedAt())
	}
}
