package browse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// mediaServer 一个假的 media 服务: down 判断某个 RPC 路径是否报「不可用」, 其余一律回空消息 (= 查成了, 真的没有)。
func mediaServer(t *testing.T, down func(path string) bool) *client.MediaClients {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down(r.URL.Path) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"unavailable","message":"假故障"}`))
			return
		}
		w.Header().Set("Content-Type", "application/proto")
	}))
	// 服务间走明文 HTTP/2, 与 pkg/server 起的服务同一种协议
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return client.NewMediaClients(srv.URL)
}

// emptyAnswer 一个「可以没有内容」的聚合端点, 与它说「没有」时的样子。
type emptyAnswer struct {
	name string
	call func(ctx context.Context, h *Handler) (none bool, err error)
}

func emptyAnswers() []emptyAnswer {
	search := func(domain api.ContentDomain, types, cursor *string) func(context.Context, *Handler) (bool, error) {
		return func(ctx context.Context, h *Handler) (bool, error) {
			r, err := h.SearchAll(ctx, api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "a", Domain: &domain, Types: types, Cursor: cursor}})
			if err != nil {
				return false, err
			}
			got := r.(api.SearchAll200JSONResponse)
			return len(got.Groups) == 0 && got.Actresses == nil, nil
		}
	}
	featured := func(domain api.ContentDomain) func(context.Context, *Handler) (bool, error) {
		return func(ctx context.Context, h *Handler) (bool, error) {
			r, err := h.GetFeatured(ctx, api.GetFeaturedRequestObject{Params: api.GetFeaturedParams{Domain: &domain}})
			if err != nil {
				return false, err
			}
			return len(r.(api.GetFeatured200JSONResponse).Items) == 0, nil
		}
	}
	anime, page2 := "anime", shared.EncodeOffsetCursor(20)
	return []emptyAnswer{
		{"搜索", search(api.ContentDomainPublic, nil, nil)},
		{"搜索 (私密)", search(api.ContentDomainPrivate, nil, nil)},
		{"搜索一类的下一页", search(api.ContentDomainPublic, &anime, &page2)},
		{"主打位", featured(api.ContentDomainPublic)},
		{"主打位 (私密)", featured(api.ContentDomainPrivate)},
		{"今日推荐", func(ctx context.Context, h *Handler) (bool, error) {
			r, err := h.GetToday(ctx, api.GetTodayRequestObject{})
			if err != nil {
				return false, err
			}
			_, none := r.(api.GetToday204Response)
			return none, nil
		}},
	}
}

// ⭐ 说「没有」的前提是真的查过: 下游全挂 → 返回那次失败; 下游都好、真的没有 → 照旧答空。
func Test聚合端点_取失败不答成没有(t *testing.T) {
	broken := &Handler{media: mediaServer(t, func(string) bool { return true })}
	empty := &Handler{media: mediaServer(t, func(string) bool { return false })}
	for _, c := range emptyAnswers() {
		t.Run(c.name, func(t *testing.T) {
			if none, err := c.call(adultCtx(), broken); connect.CodeOf(err) != connect.CodeUnavailable {
				t.Errorf("下游全挂应返回 unavailable, 实际 none=%v err=%v", none, err)
			}
			if none, err := c.call(adultCtx(), empty); err != nil || !none {
				t.Errorf("对照: 真的没有应照旧答空, 实际 none=%v err=%v", none, err)
			}
		})
	}
}

// ⭐ 只有一类取失败、其余各类都查成了但没有命中: 仍不能说「没有结果」—— 命中的可能正在没查成的那一类里。
func Test搜索_一类取失败其余没命中_不答成没有结果(t *testing.T) {
	h := &Handler{media: mediaServer(t, func(p string) bool { return strings.Contains(p, "DramaService") })}
	r, err := h.SearchAll(context.Background(), api.SearchAllRequestObject{Params: api.SearchAllParams{Q: "a"}})
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("应返回 unavailable, 实际 %+v err=%v", r, err)
	}
}

// ⭐ 片库目录: 各段都取不到 → 失败; 段是「某一类的概况」, 真的没有作品时照出一段计数为 0 的 (不是空目录)。
func Test片库目录_各段都取不到时返回失败(t *testing.T) {
	down := &Handler{media: mediaServer(t, func(string) bool { return true })}
	if r, err := down.GetLibraryOverview(context.Background(), api.GetLibraryOverviewRequestObject{}); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("各段都取不到应返回 unavailable, 实际 %+v err=%v", r, err)
	}
	part := &Handler{media: mediaServer(t, func(p string) bool { return strings.Contains(p, "AnimeService") })}
	r, err := part.GetLibraryOverview(context.Background(), api.GetLibraryOverviewRequestObject{})
	if err != nil {
		t.Fatalf("只有一类取不到时目录照出: %v", err)
	}
	got := r.(api.GetLibraryOverview200JSONResponse).Body.Sections
	for _, s := range got {
		if s.MediaType == api.MediaTypeAnime {
			t.Error("取不到的那一段应省略, ⛔ 不出计数 0")
		}
	}
	if len(got) != 3 {
		t.Errorf("其余三段应照出, 实际 %d 段", len(got))
	}
}
