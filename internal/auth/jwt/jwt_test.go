package jwt

import (
	"errors"
	"testing"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-at-least-32-bytes-long!!"

func sign(t *testing.T, method gojwt.SigningMethod, claims gojwt.MapClaims) string {
	t.Helper()
	tok, err := gojwt.NewWithClaims(method, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// 只接受本 Codec 签发的形态: HS256、签发者一致、带过期时间; 阳性对照: Encode 签的令牌照常通过。
func TestDecode_只接受本服务签发的形态(t *testing.T) {
	c, err := NewCodec(testSecret, "geass-auth", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := c.Encode(map[string]any{"sub": "u1"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(issued.Token); err != nil {
		t.Fatalf("Encode 签的令牌应通过: %v", err)
	}

	exp := time.Now().Add(time.Hour).Unix()
	for name, tok := range map[string]string{
		"HS512":  sign(t, gojwt.SigningMethodHS512, gojwt.MapClaims{"iss": "geass-auth", "exp": exp}),
		"别的签发者":  sign(t, gojwt.SigningMethodHS256, gojwt.MapClaims{"iss": "someone-else", "exp": exp}),
		"没有签发者":  sign(t, gojwt.SigningMethodHS256, gojwt.MapClaims{"exp": exp}),
		"没有过期时间": sign(t, gojwt.SigningMethodHS256, gojwt.MapClaims{"iss": "geass-auth"}),
	} {
		if _, err := c.Decode(tok); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: 应判无效, 实际 %v", name, err)
		}
	}
}

func TestNewCodec_密钥太短拒绝(t *testing.T) {
	if _, err := NewCodec("short", "geass-auth", time.Hour); err == nil {
		t.Fatal("短于 32 字节的密钥应拒绝")
	}
	if _, err := NewCodec(testSecret, "geass-auth", time.Hour); err != nil {
		t.Fatalf("32 字节以上的密钥应接受: %v", err)
	}
}
