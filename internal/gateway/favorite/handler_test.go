package favorite

import (
	"context"
	"slices"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass/gen/openapi"
	v2shared "github.com/bukahou/geass/internal/gateway/v2/shared"
)

type fakeFavorite struct {
	favoritev1connect.FavoriteServiceClient
	calls    int
	lastList *favoritev1.ListRequest
}

func (f *fakeFavorite) List(_ context.Context, r *connect.Request[favoritev1.ListRequest]) (*connect.Response[favoritev1.ListResponse], error) {
	f.calls++
	f.lastList = r.Msg
	return connect.NewResponse(&favoritev1.ListResponse{Page: &favoritev1.Page{}}), nil
}
func (f *fakeFavorite) Add(context.Context, *connect.Request[favoritev1.AddRequest]) (*connect.Response[favoritev1.AddResponse], error) {
	f.calls++
	return connect.NewResponse(&favoritev1.AddResponse{Status: &favoritev1.FavoriteStatus{}}), nil
}
func (f *fakeFavorite) Toggle(context.Context, *connect.Request[favoritev1.ToggleRequest]) (*connect.Response[favoritev1.ToggleResponse], error) {
	f.calls++
	return connect.NewResponse(&favoritev1.ToggleResponse{Status: &favoritev1.FavoriteStatus{}}), nil
}
func (f *fakeFavorite) Remove(context.Context, *connect.Request[favoritev1.RemoveRequest]) (*connect.Response[favoritev1.RemoveResponse], error) {
	f.calls++
	return connect.NewResponse(&favoritev1.RemoveResponse{Status: &favoritev1.FavoriteStatus{}}), nil
}

var (
	noPerm   = v2shared.WithPermissionSet(context.Background())
	withPerm = v2shared.WithPermissionSet(context.Background(), v2shared.PermContentAdult)
)

// v1 收藏 / 切换收藏: 无 content:adult 时成人类型 403 且不调下游; 有权限或公开类型照常。
func Test成人门禁_v1收藏写入(t *testing.T) {
	calls := map[string]func(ctx context.Context, h *Handler, mt string) error{
		"收藏": func(ctx context.Context, h *Handler, mt string) error {
			_, err := h.AddFavorite(ctx, api.AddFavoriteRequestObject{Body: &api.AddFavoriteJSONRequestBody{MediaType: mt, MediaId: 1}})
			return err
		},
		"切换收藏": func(ctx context.Context, h *Handler, mt string) error {
			_, err := h.ToggleFavorite(ctx, api.ToggleFavoriteRequestObject{Body: &api.ToggleFavoriteJSONRequestBody{MediaType: mt, MediaId: 1}})
			return err
		},
	}
	for name, run := range calls {
		f := &fakeFavorite{}
		h := NewHandler(f)
		if err := run(noPerm, h, "av"); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: 无权限 av 应 403, 实际 %v", name, err)
		}
		if f.calls != 0 {
			t.Errorf("%s: 被拒时不该调下游, 实际 %d 次", name, f.calls)
		}
		if err := run(withPerm, h, "av"); err != nil {
			t.Errorf("%s: 有权限应成功: %v", name, err)
		}
		if err := run(noPerm, h, "drama"); err != nil {
			t.Errorf("%s: 公开类型应成功: %v", name, err)
		}
		if f.calls != 2 {
			t.Errorf("%s: 应调到下游 2 次, 实际 %d", name, f.calls)
		}
	}

	// 取消收藏不设门: 它只会减少可见内容
	f := &fakeFavorite{}
	if _, err := NewHandler(f).RemoveFavorite(noPerm, api.RemoveFavoriteRequestObject{
		Body: &api.RemoveFavoriteJSONRequestBody{MediaType: "av", MediaId: 1}}); err != nil || f.calls != 1 {
		t.Errorf("取消收藏不该被门禁拦下, 实际 err=%v 调用 %d 次", err, f.calls)
	}
}

// v1 收藏列表不带类型时: 无权限只查公开类型, 有权限查全部; 点名成人类型而无权限 403。
func Test成人门禁_v1收藏列表(t *testing.T) {
	f := &fakeFavorite{}
	h := NewHandler(f)

	if _, err := h.QueryFavorites(noPerm, api.QueryFavoritesRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if f.lastList.GetMediaType() != "" || len(f.lastList.GetMediaTypes()) == 0 {
		t.Fatalf("不带类型时应按类型集合过滤, 实际 %+v", f.lastList)
	}
	if slices.Contains(f.lastList.GetMediaTypes(), "av") || !slices.Contains(f.lastList.GetMediaTypes(), "anime") {
		t.Errorf("无权限的类型集合应含 anime、不含 av: %v", f.lastList.GetMediaTypes())
	}
	if _, err := h.QueryFavorites(withPerm, api.QueryFavoritesRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.lastList.GetMediaTypes(), "av") {
		t.Errorf("有权限时类型集合应含 av: %v", f.lastList.GetMediaTypes())
	}

	threed := "threed"
	before := f.calls
	_, err := h.QueryFavorites(noPerm, api.QueryFavoritesRequestObject{Body: &api.QueryFavoritesJSONRequestBody{MediaType: &threed}})
	if connect.CodeOf(err) != connect.CodePermissionDenied || f.calls != before {
		t.Errorf("无权限点名 threed 应 403 且不调下游, 实际 err=%v 调用 %d 次", err, f.calls-before)
	}
}
