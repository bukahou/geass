package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	gojwt "github.com/golang-jwt/jwt/v5"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/auth/jwt"
)

// reasonOf 从 Verify 的错误里取结构化原因; 没有 detail 时返回 UNSPECIFIED。
func reasonOf(t *testing.T, err error) authv1.VerifyFailure_Reason {
	t.Helper()
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("应是 connect 错误, 实际 %T %v", err, err)
	}
	for _, d := range cerr.Details() {
		v, derr := d.Value()
		if derr != nil {
			continue
		}
		if f, ok := v.(*authv1.VerifyFailure); ok {
			return f.GetReason()
		}
	}
	return authv1.VerifyFailure_REASON_UNSPECIFIED
}

// Verify 失败时状态码仍是 unauthenticated, 并附结构化原因: 过期 → EXPIRED, 其余 → INVALID。
// 调用方据 detail 判断, 不读文案。
func TestVerify_失败附带结构化原因(t *testing.T) {
	const secret = "test-secret-at-least-32-bytes-long!!"
	codec, err := jwt.NewCodec(secret, "geass-auth", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI(NewService(codec))
	ctx := context.Background()

	// 用同一个密钥直接签一个已过期的令牌
	expiredToken, err := gojwt.NewWithClaims(gojwt.SigningMethodHS256, gojwt.MapClaims{
		"sub": "u1", "iss": "geass-auth", "exp": time.Now().Add(-time.Minute).Unix(),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		token string
		want  authv1.VerifyFailure_Reason
	}{
		"过期": {expiredToken, authv1.VerifyFailure_REASON_EXPIRED},
		"无效": {"not-a-jwt", authv1.VerifyFailure_REASON_INVALID},
	} {
		_, err := api.Verify(ctx, connect.NewRequest(&authv1.VerifyRequest{Token: tc.token}))
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("%s: 状态码应是 unauthenticated, 实际 %v", name, err)
		}
		if got := reasonOf(t, err); got != tc.want {
			t.Errorf("%s: 原因应是 %v, 实际 %v", name, tc.want, got)
		}
	}
}
