package shared

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

func ptrTo[T any](v T) *T { return &v }

// ⭐⭐ 不传 domain = 只有公开; 私密域的集合里只有成人类型, 公开域里一个成人类型都没有。
func TestResolveMeDomain_两个领域互不相交(t *testing.T) {
	adult := WithPermissionSet(context.Background(), PermContentAdult)
	pub, err := ResolveMeDomain(adult, nil, nil)
	if err != nil || pub.Single != "" || !slices.Contains(pub.Set, "anime") || slices.Contains(pub.Set, "av") {
		t.Fatalf("缺省应是公开集合 (含 anime 不含 av), 实际 %+v %v", pub, err)
	}
	priv, err := ResolveMeDomain(adult, ptrTo(api.ContentDomainPrivate), nil)
	if err != nil || !slices.Contains(priv.Set, "av") || !slices.Contains(priv.Set, "ura_anime") || slices.Contains(priv.Set, "anime") {
		t.Fatalf("私密集合应含 av / ura_anime 不含 anime, 实际 %+v %v", priv, err)
	}
}

func TestResolveMeDomain_mediaType与权限(t *testing.T) {
	plain := WithPermissionSet(context.Background())
	adult := WithPermissionSet(context.Background(), PermContentAdult)
	// 点名查 av 不传 domain → 领域由 av 决定 → 无权限 403, 有权限单类型
	if _, err := ResolveMeDomain(plain, nil, ptrTo(api.MediaTypeAv)); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("无权限点名 av 应 403, 实际 %v", err)
	}
	if f, err := ResolveMeDomain(adult, nil, ptrTo(api.MediaTypeUraanime)); err != nil || f.Single != "ura_anime" {
		t.Fatalf("有权限点名 uraanime 应单类型 ura_anime, 实际 %+v %v", f, err)
	}
	// 矛盾 → 400
	if _, err := ResolveMeDomain(adult, ptrTo(api.ContentDomainPublic), ptrTo(api.MediaTypeAv)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("public + av 应 400, 实际 %v", err)
	}
	// 私密域无权限 → 403
	if _, err := ResolveMeDomain(plain, ptrTo(api.ContentDomainPrivate), nil); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("无权限请求私密域应 403, 实际 %v", err)
	}
}
