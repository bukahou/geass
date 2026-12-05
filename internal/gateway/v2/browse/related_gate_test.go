package browse

import (
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⭐ 私密类型的 related: handler 自己判门禁 (访客 401 / 无权限 403), ⛔ 不只靠网关的前缀门禁 ——
// 与 detail / voice related 同一条规矩: 前缀配置哪天改了, 这一层还在。
// media 为空: 门禁之前一旦打下游就 panic (这里转成失败)。
// 阳性对照: 有 content:adult 时越过门禁、去打下游 (于是 panic 被捕获为「到达下游」)。
func Test私密类型related_handler自己判门禁(t *testing.T) {
	h := &Handler{}
	calls := map[string]func(ctx context.Context) error{
		"av": func(ctx context.Context) error {
			_, err := h.GetAvRelated(ctx, api.GetAvRelatedRequestObject{Id: 1})
			return err
		},
		"uraanime": func(ctx context.Context) error {
			_, err := h.GetUraanimeRelated(ctx, api.GetUraanimeRelatedRequestObject{Id: 1})
			return err
		},
		"threed": func(ctx context.Context) error {
			_, err := h.GetThreedRelated(ctx, api.GetThreedRelatedRequestObject{Id: 1})
			return err
		},
		"clip": func(ctx context.Context) error {
			_, err := h.GetClipRelated(ctx, api.GetClipRelatedRequestObject{Id: 1})
			return err
		},
	}
	visitor := context.Background()
	noAdult := shared.WithPermissionSet(context.Background())
	for name, call := range calls {
		if err, reached := callGuarded(call, visitor); reached || connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("%s: 访客应 401 且不打下游, 实际 err=%v 到达下游=%v", name, err, reached)
		}
		if err, reached := callGuarded(call, noAdult); reached || connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: 无权限应 403 且不打下游, 实际 err=%v 到达下游=%v", name, err, reached)
		}
		if _, reached := callGuarded(call, adultCtx()); !reached {
			t.Errorf("%s: 有 content:adult 应越过门禁去打下游 (阳性对照)", name)
		}
	}
}

// callGuarded 调一次; 打到 (空的) 下游时 panic, 记为 reached=true。
func callGuarded(call func(context.Context) error, ctx context.Context) (err error, reached bool) {
	defer func() {
		if r := recover(); r != nil {
			reached, err = true, fmt.Errorf("到达下游: %v", r)
		}
	}()
	return call(ctx), false
}
