package library

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

func missingJSON(t *testing.T, body any) string {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Missing json.RawMessage `json:"missing"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	return string(got.Missing)
}

// 在追 / 更新了 / 片单成员: 某一类的卡片没取到时说明缺几部; 作品已删的照旧只是跳过, 不算没取到。
func Test我的片库_少了几部要说明(t *testing.T) {
	refs := []*libraryv1.MediaRef{{MediaType: "anime", MediaId: 1}, {MediaType: "drama", MediaId: 8}, {MediaType: "drama", MediaId: 9}}
	down := connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
	for name, call := range map[string]func(*Handler) (any, error){
		"在追": func(h *Handler) (any, error) {
			return h.ListFollows(context.Background(), api.ListFollowsRequestObject{})
		},
		"更新了": func(h *Handler) (any, error) {
			return h.ListUpdates(context.Background(), api.ListUpdatesRequestObject{})
		},
		"片单成员": func(h *Handler) (any, error) {
			return h.GetCollection(context.Background(), api.GetCollectionRequestObject{Id: 1})
		},
	} {
		t.Run(name, func(t *testing.T) {
			on := func(dramaErr error) string {
				r, err := call(NewHandler(fixedLibrary{refs: refs}, &client.MediaClients{Anime: animeOf{}, Drama: dramaOf{err: dramaErr}}))
				if err != nil {
					t.Fatal(err)
				}
				return missingJSON(t, r)
			}
			if got, want := on(down), `[{"count":2,"domain":"public","kind":"items","mediaType":"drama"}]`; got != want {
				t.Errorf("应说明缺 2 部剧集: %s, 实际 %q", want, got)
			}
			if got := on(nil); got != "" {
				t.Errorf("对照: 作品已删 (查成了, 没有) 不算没取到, 实际 %s", got)
			}
		})
	}
}

// partialLibrary 片库服务自己有一块没算出来: 某一类的最新集数 / 某个内置片单。
type partialLibrary struct {
	fixedLibrary
	types, autoKeys []string
	collections     []*libraryv1.Collection
}

func (f partialLibrary) ListFollowUpdates(ctx context.Context, r *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	resp, err := f.fixedLibrary.ListFollowUpdates(ctx, r)
	resp.Msg.FailedMediaTypes = f.types
	return resp, err
}

func (f partialLibrary) ListCollections(context.Context, *connect.Request[libraryv1.ListCollectionsRequest]) (*connect.Response[libraryv1.ListCollectionsResponse], error) {
	return connect.NewResponse(&libraryv1.ListCollectionsResponse{Items: f.collections, FailedAutoKeys: f.autoKeys}), nil
}

func Test更新了_整类没取到要说明(t *testing.T) {
	lib := partialLibrary{fixedLibrary: fixedLibrary{refs: []*libraryv1.MediaRef{{MediaType: "anime", MediaId: 1}}}, types: []string{"drama"}}
	r, err := NewHandler(lib, &client.MediaClients{Anime: animeOf{}}).ListUpdates(context.Background(), api.ListUpdatesRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := missingJSON(t, r), `[{"domain":"public","kind":"mediaType","mediaType":"drama"}]`; got != want {
		t.Errorf("应为 %s, 实际 %q", want, got)
	}
}

// 片单列表: 内置片单没算出来要说明; 一个片单都没有、而有内置片单没算出来 → 失败。
// 封面堆取不到只是少了点缀, 不说。
func Test片单列表_内置片单没算出来要说明(t *testing.T) {
	down := connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
	mine := []*libraryv1.Collection{{Id: 1, Name: "片单", ItemCount: 1, Preview: []*libraryv1.MediaRef{{MediaType: "anime", MediaId: 1}}}}
	list := func(cs []*libraryv1.Collection, keys []string, animeErr error) (api.ListCollectionsResponseObject, error) {
		h := NewHandler(partialLibrary{collections: cs, autoKeys: keys}, &client.MediaClients{Anime: animeOf{err: animeErr}})
		return h.ListCollections(context.Background(), api.ListCollectionsRequestObject{})
	}
	r, err := list(mine, []string{"favorites"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := missingJSON(t, r), `[{"count":1,"kind":"collections"}]`; got != want {
		t.Errorf("应为 %s, 实际 %q", want, got)
	}
	if r, err := list(nil, []string{"favorites"}, nil); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("一个片单都没拿到应返回 unavailable, 实际 %+v err=%v", r, err)
	}
	r, err = list(mine, nil, down)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(r); strings.Contains(string(b), "missing") {
		t.Errorf("封面堆取不到不该说: %s", b)
	}
}
