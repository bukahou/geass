package browse

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/pkg/identity"
)

// 片库目录各段的「能收藏 / 能追 / 记历史」「公开还是私密」, 与「有新集」的合计。

var errRuleDown = connect.NewError(connect.CodeUnavailable, errors.New("假故障"))

type favRules struct {
	favoritev1connect.FavoriteServiceClient
	types []string // nil = 取失败
}

func (f favRules) ListFavoritableTypes(context.Context, *connect.Request[favoritev1.ListFavoritableTypesRequest]) (*connect.Response[favoritev1.ListFavoritableTypesResponse], error) {
	if f.types == nil {
		return nil, errRuleDown
	}
	return connect.NewResponse(&favoritev1.ListFavoritableTypesResponse{MediaTypes: f.types}), nil
}

type histRules struct {
	historyv1connect.HistoryServiceClient
	types []string
}

func (f histRules) ListRecordedTypes(context.Context, *connect.Request[historyv1.ListRecordedTypesRequest]) (*connect.Response[historyv1.ListRecordedTypesResponse], error) {
	return connect.NewResponse(&historyv1.ListRecordedTypesResponse{MediaTypes: f.types}), nil
}

// libRules 能追的类型 + 我追的作品里有新集的那些 (updates: 下游写法的类型, 一部一条)。
type libRules struct {
	libraryv1connect.LibraryServiceClient
	types           []string
	updates, failed []string
}

func (f libRules) ListFollowableTypes(context.Context, *connect.Request[libraryv1.ListFollowableTypesRequest]) (*connect.Response[libraryv1.ListFollowableTypesResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowableTypesResponse{MediaTypes: f.types}), nil
}

func (f libRules) ListFollows(context.Context, *connect.Request[libraryv1.ListFollowsRequest]) (*connect.Response[libraryv1.ListFollowsResponse], error) {
	return connect.NewResponse(&libraryv1.ListFollowsResponse{}), nil
}

func (f libRules) ListFollowUpdates(context.Context, *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	out := &libraryv1.ListFollowUpdatesResponse{FailedMediaTypes: f.failed}
	for i, mt := range f.updates {
		out.Items = append(out.Items, &libraryv1.FollowUpdate{Media: &libraryv1.MediaRef{MediaType: mt, MediaId: int64(i + 1)}})
	}
	return connect.NewResponse(out), nil
}

func overviewOf(t *testing.T, h *Handler, ctx context.Context) api.LibraryOverview {
	t.Helper()
	h.media = mediaServer(t, func(string) bool { return false })
	r, err := h.GetLibraryOverview(ctx, api.GetLibraryOverviewRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	return r.(api.GetLibraryOverview200JSONResponse).Body
}

func signedIn(perms ...string) context.Context {
	h := http.Header{}
	h.Set(identity.HeaderUserID, "u1")
	return client.WithForwardedMetadata(shared.WithPermissions(context.Background(), h, permAnswer{perms: perms}), h)
}

func flag(v *bool) string {
	switch {
	case v == nil:
		return "缺失"
	case *v:
		return "能"
	}
	return "不能"
}

// 每一段照下游的回答给; 下游的写法 (ura_anime) 要对得上契约的类型。
func Test片库目录_各段能做什么由下游说(t *testing.T) {
	h := &Handler{
		favorite: favRules{types: []string{"anime", "movie", "ura_anime"}},
		history:  histRules{types: []string{"anime", "voice"}},
		lib:      libRules{types: []string{"anime"}},
	}
	want := map[api.MediaType][3]string{ // 收藏 / 追 / 历史
		api.MediaTypeAnime:    {"能", "能", "能"},
		api.MediaTypeMovie:    {"能", "不能", "不能"},
		api.MediaTypeAlbum:    {"不能", "不能", "不能"},
		api.MediaTypeUraanime: {"能", "不能", "不能"},
		api.MediaTypeVoice:    {"不能", "不能", "能"},
	}
	seen := 0
	for _, s := range overviewOf(t, h, signedIn(shared.PermContentAdult)).Sections {
		if w, ok := want[s.MediaType]; ok {
			seen++
			if got := [3]string{flag(s.CanFavorite), flag(s.CanFollow), flag(s.RecordsHistory)}; got != w {
				t.Errorf("%s: 收藏 / 追 / 历史应为 %v, 实际 %v", s.MediaType, w, got)
			}
		}
		domain := api.ContentDomainPublic
		if shared.IsAdultType(s.MediaType) {
			domain = api.ContentDomainPrivate
		}
		if s.Domain == nil || *s.Domain != domain {
			t.Errorf("%s: domain 应为 %s, 实际 %v", s.MediaType, domain, s.Domain)
		}
	}
	if seen != len(want) {
		t.Fatalf("应看到 %d 段, 实际 %d", len(want), seen)
	}
}

// 访客也要知道 (与人无关); 问不出来的那一条缺失, ⛔ 不填 false —— 那等于说「都不能收藏」。
func Test片库目录_规则问不出来时缺失(t *testing.T) {
	h := &Handler{favorite: favRules{}, history: histRules{types: []string{"anime"}}, lib: libRules{types: []string{"anime"}}}
	for _, s := range overviewOf(t, h, context.Background()).Sections {
		if s.CanFavorite != nil {
			t.Errorf("%s: favorite 没答上来, canFavorite 应缺失, 实际 %v", s.MediaType, *s.CanFavorite)
		}
		if s.CanFollow == nil || s.RecordsHistory == nil {
			t.Errorf("%s: 另两条照给, 实际 %s / %s", s.MediaType, flag(s.CanFollow), flag(s.RecordsHistory))
		}
	}
}

func Test片库目录_有新集的合计(t *testing.T) {
	num := func(v *int) int {
		if v == nil {
			return -1
		}
		return *v
	}
	for _, c := range []struct {
		name            string
		ctx             context.Context
		updates, failed []string
		public, private int // -1 = 缺失
	}{
		{"公开各类相加", signedIn(), []string{"anime", "anime", "drama"}, nil, 3, -1},
		{"一部都没有", signedIn(), nil, nil, 0, -1},
		{"有一类没取到: 不给偏小的数", signedIn(), []string{"anime", "anime"}, []string{"drama"}, -1, -1},
		{"有私密权限: 两边各算各的", signedIn(shared.PermContentAdult), []string{"anime", "ura_anime", "ura_anime"}, nil, 1, 2},
		{"只有私密的一类没取到: 公开的照给", signedIn(shared.PermContentAdult), []string{"anime"}, []string{"ura_anime"}, 1, -1},
		{"没有权限的人看不到私密的数", signedIn(), []string{"anime", "ura_anime"}, nil, 1, -1},
		{"访客", context.Background(), []string{"anime"}, nil, -1, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := overviewOf(t, &Handler{lib: libRules{updates: c.updates, failed: c.failed}}, c.ctx)
			if got := num(o.PublicUpdates); got != c.public {
				t.Errorf("公开合计应为 %d, 实际 %d", c.public, got)
			}
			if got := num(o.PrivateUpdates); got != c.private {
				t.Errorf("私密合计应为 %d, 实际 %d", c.private, got)
			}
		})
	}
}

// 搜索的合计 = 各组总数相加; 有没搜成的类时缺失。
func Test搜索_合计(t *testing.T) {
	media := func(down string) *client.MediaClients {
		m := mediaServer(t, func(p string) bool { return down != "" && strings.Contains(p, down) })
		m.Anime = oneAnime{}
		return m
	}
	total := func(down, q string) *int64 {
		r, err := (&Handler{media: media(down)}).SearchAll(context.Background(), api.SearchAllRequestObject{Params: api.SearchAllParams{Q: q}})
		if err != nil {
			t.Fatal(err)
		}
		return r.(api.SearchAll200JSONResponse).Total
	}
	if v := total("", "a"); v == nil || *v != 1 {
		t.Errorf("都搜成时应为 1, 实际 %v", v)
	}
	if v := total("DramaService", "a"); v != nil {
		t.Errorf("剧集没搜成, 合计应缺失, 实际 %d", *v)
	}
	if v := total("", " "); v == nil || *v != 0 {
		t.Errorf("空关键词应为 0, 实际 %v", v)
	}
}
