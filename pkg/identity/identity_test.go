package identity

import (
	"net/http"
	"testing"

	"connectrpc.com/connect"
)

func TestUserIDFromHeader(t *testing.T) {
	for name, tc := range map[string]struct {
		value string
		ok    bool
	}{
		"合法": {"01a0ffff-0000-7000-8000-00000000f001", true},
		"缺失": {"", false},
		"非法": {"not-a-uuid", false},
		"零值": {"00000000-0000-0000-0000-000000000000", false},
	} {
		h := http.Header{}
		if tc.value != "" {
			h.Set("x-user-id", tc.value) // 头名不区分大小写
		}
		id, err := UserIDFromHeader(h)
		if tc.ok && (err != nil || id.String() != tc.value) {
			t.Errorf("%s: 应解析成功, 实际 %v %v", name, id, err)
		}
		if !tc.ok && connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("%s: 应 unauthenticated, 实际 %v", name, err)
		}
	}
}
