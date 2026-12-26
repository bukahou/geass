package browse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/pkg/identity"
)

// oneAnime / oneAv 搜什么都命中一部的假下游。
type oneAnime struct {
	animev1connect.AnimeServiceClient
}

func (oneAnime) SearchByKeyword(context.Context, *connect.Request[animev1.SearchByKeywordRequest]) (*connect.Response[animev1.SearchByKeywordResponse], error) {
	return connect.NewResponse(&animev1.SearchByKeywordResponse{Page: &animev1.Page{Items: []*animev1.Anime{{Id: 1}}, Total: 1}}), nil
}

type oneAv struct{ avv1connect.AVServiceClient }

func (oneAv) SearchByKeyword(context.Context, *connect.Request[avv1.SearchByKeywordRequest]) (*connect.Response[avv1.SearchByKeywordResponse], error) {
	return connect.NewResponse(&avv1.SearchByKeywordResponse{Page: &avv1.Page{Items: []*avv1.AV{{Id: 1}}, Total: 1}}), nil
}

// visited 把响应真的写出去, 取回客户端看到的 JSON。
func visited(t *testing.T, r interface {
	VisitGetLibraryOverviewResponse(http.ResponseWriter) error
}) string {
	t.Helper()
	w := httptest.NewRecorder()
	if err := r.VisitGetLibraryOverviewResponse(w); err != nil {
		t.Fatal(err)
	}
	return w.Body.String()
}

func missingOf(t *testing.T, body []byte) string {
	t.Helper()
	var got struct {
		Missing json.RawMessage `json:"missing"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	return string(got.Missing)
}

// 有命中、但有的类没搜成: 说明是哪几类; 真的没命中的类不算 (固定顺序, 与哪个先失败无关)。
func Test搜索_没搜成的类要说明(t *testing.T) {
	search := func(ctx context.Context, h *Handler, domain api.ContentDomain) string {
		r, err := h.SearchAll(ctx, api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "a", Domain: &domain}})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(r)
		return missingOf(t, b)
	}
	some := &Handler{media: mediaServer(t, func(p string) bool {
		return strings.Contains(p, "SearchSongs") || strings.Contains(p, "DramaService")
	})}
	some.media.Anime = oneAnime{}
	if got, want := search(context.Background(), some, api.ContentDomainPublic), `[{"domain":"public","kind":"mediaType","mediaType":"drama"},{"domain":"public","kind":"mediaType","mediaType":"song"}]`; got != want {
		t.Errorf("应为 %s, 实际 %q", want, got)
	}
	none := &Handler{media: mediaServer(t, func(string) bool { return false })}
	none.media.Anime = oneAnime{}
	if got := search(context.Background(), none, api.ContentDomainPublic); got != "" {
		t.Errorf("对照: 都搜成了不该出现 missing, 实际 %s", got)
	}

	// 私密域: 「主演」那一组没有类型可说
	private := &Handler{media: mediaServer(t, func(string) bool { return false })}
	private.media.Av = struct {
		oneAv
		failingStats
	}{}
	if got, want := search(adultCtx(), private, api.ContentDomainPrivate), `[{"kind":"actresses"}]`; got != want {
		t.Errorf("主演没搜成: 应为 %s, 实际 %q", want, got)
	}
}

type failingStats struct{}

func (failingStats) ListFacetStats(context.Context, *connect.Request[avv1.ListFacetStatsRequest]) (*connect.Response[avv1.ListFacetStatsResponse], error) {
	return nil, connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
}

// permAnswer 用户服务对「这个人有哪些权限」的回答。
type permAnswer struct {
	perms []string
	err   error
}

func (p permAnswer) GetPermissions(context.Context, string) ([]string, bool, error) {
	return p.perms, true, p.err
}

func userCtx(src shared.PermissionSource) context.Context {
	h := http.Header{}
	h.Set(identity.HeaderUserID, "u1")
	return shared.WithPermissions(context.Background(), h, src)
}

// 片库目录: 哪一段没取到说哪一段, 而且只说这个人本来就看得到的段。
// 登录了但权限没查成: 照给公开部分, 提示一句中性的「有一部分没取到」—— 两种人此时拿到的逐字节相同, 不说缺的是哪一类。
func Test片库目录_缺的段与没查成的权限(t *testing.T) {
	down := func(service string) func(string) bool {
		return func(p string) bool { return service != "" && strings.Contains(p, service) }
	}
	open := func(ctx context.Context, failing string) string {
		r, err := (&Handler{media: mediaServer(t, down(failing))}).GetLibraryOverview(ctx, api.GetLibraryOverviewRequestObject{})
		if err != nil {
			t.Fatal(err)
		}
		return visited(t, r)
	}
	guest := shared.WithPermissions(context.Background(), http.Header{}, permAnswer{err: errors.New("用户服务不可用")})
	plain := userCtx(permAnswer{perms: []string{"content:view"}})
	adult := userCtx(permAnswer{perms: []string{shared.PermContentAdult}})
	unknown := userCtx(permAnswer{err: errors.New("用户服务不可用")})

	for _, c := range []struct {
		name, failing string
		ctx           context.Context
		want          string
	}{
		{"都取到 (访客)", "", guest, ""},
		{"都取到 (普通)", "", plain, ""},
		{"都取到 (有私密权限)", "", adult, ""},
		{"公开的一段没取到", "MovieService", plain, `[{"domain":"public","kind":"mediaType","mediaType":"movie"}]`},
		{"私密的一段没取到 (有权限的人)", "ClipService", adult, `[{"domain":"private","kind":"mediaType","mediaType":"clip"}]`},
		{"私密的一段没取到 (普通)", "ClipService", plain, ""},
		{"私密的一段没取到 (访客)", "ClipService", guest, ""},
		{"权限没查成", "", unknown, `[{"kind":"unspecified"}]`},
		{"权限没查成, 公开的一段也没取到", "MovieService", unknown, `[{"domain":"public","kind":"mediaType","mediaType":"movie"},{"kind":"unspecified"}]`},
	} {
		body := open(c.ctx, c.failing)
		if got := missingOf(t, []byte(body)); got != c.want {
			t.Errorf("%s: missing 应为 %q, 实际 %q", c.name, c.want, got)
		}
		if c.ctx == adult {
			continue
		}
		for _, word := range []string{"av", "uraanime", "threed", "clip", "voice", "private", "adult"} {
			if strings.Contains(body, `"`+word) {
				t.Errorf("%s: 响应里出现了 %q: %s", c.name, word, body)
			}
		}
	}
}

// updatesPartly 在追: 动画有一部更新, 剧集的最新集数这次没取到。
type updatesPartly struct {
	libraryv1connect.LibraryServiceClient
}

func (updatesPartly) ListFollows(context.Context, *connect.Request[libraryv1.ListFollowsRequest]) (*connect.Response[libraryv1.ListFollowsResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowsResponse{}), nil
}

func (updatesPartly) ListFollowUpdates(context.Context, *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowUpdatesResponse{
		Items:            []*libraryv1.FollowUpdate{{Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: 1}}},
		FailedMediaTypes: []string{"drama"},
	}), nil
}

func (updatesPartly) ListFollowableTypes(context.Context, *connect.Request[libraryv1.ListFollowableTypesRequest]) (*connect.Response[libraryv1.ListFollowableTypesResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowableTypesResponse{}), nil
}

// 目录各段的「更新几部」: 这次没取到的那一类省略, ⛔ 不报 0; 真的没有更新的类型照报 0。
func Test片库目录_没取到的更新数不报零(t *testing.T) {
	h := http.Header{}
	h.Set(identity.HeaderUserID, "u1")
	ctx := client.WithForwardedMetadata(shared.WithPermissions(context.Background(), h, permAnswer{}), h)
	r, err := (&Handler{media: mediaServer(t, func(string) bool { return false }), lib: updatesPartly{}}).GetLibraryOverview(ctx, api.GetLibraryOverviewRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[api.MediaType]any{api.MediaTypeAnime: 1, api.MediaTypeDrama: nil, api.MediaTypeMovie: 0, api.MediaTypeAlbum: 0}
	for _, s := range r.(api.GetLibraryOverview200JSONResponse).Body.Sections {
		var got any
		if s.Updates != nil {
			got = *s.Updates
		}
		if got != want[s.MediaType] {
			t.Errorf("%s: 更新数应为 %v, 实际 %v", s.MediaType, want[s.MediaType], got)
		}
	}
}
