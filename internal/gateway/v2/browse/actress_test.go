package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 主演目录本身就是信息 ("库里有哪些 av 主演"), 无 content:adult 不可见。
// ⚠️ 阳性对照: 有权限时 handler 必须越过门禁走到下游 —— 下游为 nil 会 panic,
// 以 recover 到 panic 作为"已通过门禁"的证据; 否则这个测试分不出"被拦"与"没被拦"。
func Test主演目录_无权者被拒(t *testing.T) {
	h := &Handler{}
	_, err := h.ListAvActresses(shared.WithPermissionSet(context.Background()), api.ListAvActressesRequestObject{})
	if got := code(t, err); got != connect.CodePermissionDenied {
		t.Fatalf("期望 permission_denied, 实际 %s", got)
	}
}

func Test主演目录_有权者通过门禁(t *testing.T) {
	h := &Handler{}
	passed := false
	func() {
		defer func() { passed = recover() != nil }()
		_, _ = h.ListAvActresses(shared.WithPermissionSet(context.Background(), shared.PermContentAdult), api.ListAvActressesRequestObject{})
	}()
	if !passed {
		t.Fatal("有 content:adult 时应越过门禁走到下游 (下游为 nil 应 panic)")
	}
}
