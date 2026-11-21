package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

type stubPermissions struct {
	perms []string
	calls int
}

func (s *stubPermissions) GetPermissions(context.Context, string) ([]string, bool, error) {
	s.calls++
	return s.perms, true, nil
}

// v1 的中间件必须把权限解析器装进 ctx —— 没装的话 v1 收藏 / 历史的门禁对有权限的用户也判成无权。
// 阳性对照: 匿名请求 (无 X-User-Id) 判成无权且不去查。
func Test中间件_v1装上权限解析器(t *testing.T) {
	src := &stubPermissions{perms: []string{v2shared.PermContentAdult}}
	var granted bool
	handler := forwardMetadata(src)(func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, _ any) (any, error) {
		granted = v2shared.HasPermission(ctx, v2shared.PermContentAdult)
		return nil, nil
	}, "AddFavorite")

	r := httptest.NewRequest(http.MethodPost, "/api/favorite/add", nil)
	r.Header.Set("X-User-Id", "01a0ffff-0000-7000-8000-00000000f001")
	if _, err := handler(context.Background(), httptest.NewRecorder(), r, nil); err != nil {
		t.Fatal(err)
	}
	if !granted || src.calls != 1 {
		t.Fatalf("登录且有 content:adult 的请求应判为有权 (查一次), 实际 granted=%v 查了 %d 次", granted, src.calls)
	}

	anon := httptest.NewRequest(http.MethodPost, "/api/favorite/add", nil)
	if _, err := handler(context.Background(), httptest.NewRecorder(), anon, nil); err != nil {
		t.Fatal(err)
	}
	if granted || src.calls != 1 {
		t.Fatalf("匿名请求应判为无权且不查, 实际 granted=%v 查了 %d 次", granted, src.calls)
	}
}
