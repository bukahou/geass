package shared

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 三种调用者都走真实的装配路径 (WithPermissions + 网关注入的头), ⛔ 不用测试捷径:
// 访客 = 没有 X-User-Id (可选登录路径上没带 token); 其余两种是登录用户, 权限由下游查出。
func gateCallers() (guest, noPerm, adult context.Context) {
	guest = WithPermissions(context.Background(), http.Header{}, &fakePermSource{perms: []string{PermContentAdult}, active: true})
	noPerm = WithPermissions(context.Background(), hdr("X-User-Id", "u1"), &fakePermSource{active: true})
	adult = WithPermissions(context.Background(), hdr("X-User-Id", "u1"), &fakePermSource{perms: []string{PermContentAdult}, active: true})
	return
}

// ⭐ 私密门禁区分「没登录」与「登录了但没有权限」: 前者 401 (客户端据此引导登录), 后者 403。
func Test私密门禁_没登录401_无权限403_有权限放行(t *testing.T) {
	guest, noPerm, adult := gateCallers()
	gates := map[string]func(context.Context) error{
		"RequireAdult(av)":            func(ctx context.Context) error { return RequireAdult(ctx, api.MediaTypeAv) },
		"RequireAdultDownstream(ura)": func(ctx context.Context) error { return RequireAdultDownstream(ctx, "ura_anime") },
		"ResolveMeDomain(domain=private)": func(ctx context.Context) error {
			_, err := ResolveMeDomain(ctx, ptrTo(api.ContentDomainPrivate), nil)
			return err
		},
		"ResolveMeDomain(mediaType=voice)": func(ctx context.Context) error {
			_, err := ResolveMeDomain(ctx, nil, ptrTo(api.MediaTypeVoice))
			return err
		},
	}
	for name, gate := range gates {
		if err := gate(guest); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("%s: 访客应 401 (unauthenticated), 实际 %v", name, err)
		}
		if err := gate(noPerm); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: 登录但无权限应 403, 实际 %v", name, err)
		}
		if err := gate(adult); err != nil {
			t.Errorf("%s: 有权限应放行, 实际 %v", name, err)
		}
	}
}

// 访客的判定只看【有没有登录身份】: 下游即使说有权限也不该被问到 (访客没有 user id 可查), 也不该因此放行。
func Test私密门禁_访客不查权限也不放行(t *testing.T) {
	src := &fakePermSource{perms: []string{PermContentAdult}, active: true}
	guest := WithPermissions(context.Background(), http.Header{}, src)
	if err := RequireAdult(guest, api.MediaTypeAv); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("访客应 401, 实际 %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("访客没有 user id, 不该查权限, 实际查了 %d 次", src.calls)
	}
}

// 受限前缀上网关已注入权限头 (登录用户): 头里没有 content:adult → 403, ⛔ 不是 401。
func Test私密门禁_有权限头的登录用户无权时403(t *testing.T) {
	ctx := WithPermissions(context.Background(), hdr("X-User-Id", "u1", "X-User-Permissions", "user:manage"), nil)
	if err := RequireAdult(ctx, api.MediaTypeAv); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("登录但无权限应 403, 实际 %v", err)
	}
}

// 公开类型 / 公开领域对谁都放行 (访客也是)。
func Test私密门禁_公开内容访客放行(t *testing.T) {
	guest, _, _ := gateCallers()
	if err := RequireAdult(guest, api.MediaTypeAnime); err != nil {
		t.Fatalf("公开类型访客应放行, 实际 %v", err)
	}
	if _, err := ResolveMeDomain(guest, nil, nil); err != nil {
		t.Fatalf("公开领域访客应放行, 实际 %v", err)
	}
}
