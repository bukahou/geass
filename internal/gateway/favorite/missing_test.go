package favorite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass/gen/openapi"
)

type fixedFavorites struct {
	favoritev1connect.FavoriteServiceClient
	items []*favoritev1.FavoriteItem
}

func (f fixedFavorites) List(context.Context, *connect.Request[favoritev1.ListRequest]) (*connect.Response[favoritev1.ListResponse], error) {
	return connect.NewResponse(&favoritev1.ListResponse{Page: &favoritev1.Page{Items: f.items, Total: int64(len(f.items))}}), nil
}

// v1 收藏列表: 整页的作品信息都没取到 → 报错; 部分没取到、作品已删都与以前一样 (不加字段)。
func Test收藏_v1整页没取到时报错(t *testing.T) {
	ok := &favoritev1.FavoriteItem{MediaId: 1, MediaType: "anime", MediaInfo: &favoritev1.MediaInfo{Id: 1, Title: "T"}}
	deleted := &favoritev1.FavoriteItem{MediaId: 2, MediaType: "anime"}
	unfetched := &favoritev1.FavoriteItem{MediaId: 3, MediaType: "drama", MediaInfoFailed: true}
	for _, c := range []struct {
		name   string
		items  []*favoritev1.FavoriteItem
		failed bool
	}{
		{"整页没取到", []*favoritev1.FavoriteItem{unfetched, deleted}, true},
		{"部分没取到", []*favoritev1.FavoriteItem{unfetched, ok}, false},
		{"整页都已删", []*favoritev1.FavoriteItem{deleted}, false},
		{"一部都没有", nil, false},
	} {
		r, err := NewHandler(fixedFavorites{items: c.items}).QueryFavorites(noPerm, api.QueryFavoritesRequestObject{})
		if c.failed {
			if connect.CodeOf(err) != connect.CodeUnavailable {
				t.Errorf("%s: 应返回 unavailable, 实际 %+v err=%v", c.name, r, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := len(r.(api.QueryFavorites200JSONResponse).List); got != len(c.items) {
			t.Errorf("%s: 条目应都在, 实际 %d", c.name, got)
		}
		if b, _ := json.Marshal(r); strings.Contains(string(b), "issing") || strings.Contains(string(b), "ailed") {
			t.Errorf("%s: v1 不加字段: %s", c.name, b)
		}
	}
}
