package accessclaims

import (
	"maps"
	"testing"

	"google.golang.org/protobuf/proto"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
)

func full() *authv1.AccessClaims {
	return &authv1.AccessClaims{UserId: "u1", Username: "tester", SessionId: "42"}
}

// 键名写死成字面量: 它们在已经发出去的令牌里, 改了就读不出旧令牌。
func TestToJWT_键名不变(t *testing.T) {
	want := map[string]any{"userId": "u1", "username": "tester", "sid": "42"}
	if got := ToJWT(full()); !maps.Equal(got, want) {
		t.Errorf("应是 %v, 实际 %v", want, got)
	}
}

// 契约里加了字段而这里没跟上 (写进令牌或读出来少一项) 时失败。
func TestJWT_每个字段都能来回(t *testing.T) {
	fields := (&authv1.AccessClaims{}).ProtoReflect().Descriptor().Fields()
	if got := len(ToJWT(full())); got != fields.Len() {
		t.Errorf("契约有 %d 项, 写进令牌的有 %d 项", fields.Len(), got)
	}
	if got := FromJWT(ToJWT(full())); !proto.Equal(got, full()) {
		t.Errorf("转一个来回应相同, 实际 %v", got)
	}
	got := full().ProtoReflect()
	for i := range fields.Len() {
		if !got.Has(fields.Get(i)) {
			t.Errorf("本测试的样例没有给 %s 赋值", fields.Get(i).Name())
		}
	}
}

func TestFromJWT_没有的与类型不对的留空(t *testing.T) {
	if got := FromJWT(map[string]any{"userId": float64(7), "sid": true}); !proto.Equal(got, &authv1.AccessClaims{}) {
		t.Errorf("应全空, 实际 %v", got)
	}
	if got := FromJWT(nil); got == nil || !proto.Equal(got, &authv1.AccessClaims{}) {
		t.Errorf("空输入应给空内容, 实际 %v", got)
	}
}

func TestValidate(t *testing.T) {
	for name, tc := range map[string]struct {
		claims *authv1.AccessClaims
		ok     bool
	}{
		"齐全":    {full(), true},
		"登录名为空": {&authv1.AccessClaims{UserId: "u1", SessionId: "42"}, true},
		"没有用户":  {&authv1.AccessClaims{Username: "x", SessionId: "42"}, false},
		"没有会话":  {&authv1.AccessClaims{UserId: "u1", Username: "x"}, false},
		"没有内容":  {nil, false},
	} {
		if err := Validate(tc.claims); (err == nil) != tc.ok {
			t.Errorf("%s: 应通过=%v, 实际 %v", name, tc.ok, err)
		}
	}
}
