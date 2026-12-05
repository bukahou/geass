package browse

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 私密分支在 handler 里判的端点 (路径前缀门禁够不着它们): 访客 401、登录但无权限 403, 都在取数之前
// (media 为 nil, 打下游就 panic)。⭐ 判断只在 shared 一处, 这里逐个确认每个入口都走到了它。
func Test私密分支_访客401_无权限403(t *testing.T) {
	h := &Handler{}
	guest := shared.WithPermissions(context.Background(), http.Header{}, nil)
	noPerm := shared.WithPermissionSet(context.Background())
	private := api.ContentDomainPrivate
	calls := map[string]func(context.Context) error{
		"featured?domain=private": func(ctx context.Context) error {
			_, err := h.GetFeatured(ctx, api.GetFeaturedRequestObject{Params: api.GetFeaturedParams{Domain: &private}})
			return err
		},
		"search?domain=private": func(ctx context.Context) error {
			_, err := h.SearchAll(ctx, api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "a", Domain: &private}})
			return err
		},
		"search?domain=private (空查询)": func(ctx context.Context) error {
			_, err := h.SearchAll(ctx, api.SearchAllRequestObject{Params: api.SearchAllParams{Domain: &private}})
			return err
		},
		"facet-summary?mediaType=av": func(ctx context.Context) error {
			_, err := h.GetFacetSummary(ctx, api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
				MediaType: api.MediaTypeAv, Field: api.FacetFieldActress, Value: "x"}})
			return err
		},
		"by-facet?mediaType=av": func(ctx context.Context) error {
			_, err := h.BrowseByFacet(ctx, api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
				MediaType: api.MediaTypeAv, Field: api.FacetFieldActress, Value: "x"}})
			return err
		},
	}
	for name, call := range calls {
		if err := call(guest); code(t, err) != connect.CodeUnauthenticated {
			t.Errorf("%s: 访客应 401, 实际 %v", name, err)
		}
		if err := call(noPerm); code(t, err) != connect.CodePermissionDenied {
			t.Errorf("%s: 登录但无权限应 403, 实际 %v", name, err)
		}
	}
}
