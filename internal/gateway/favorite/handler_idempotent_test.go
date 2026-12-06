package favorite

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	api "github.com/bukahou/geass/gen/openapi"
)

// scriptedFavorite 按字段回放下游的 Add / Remove 结果。
type scriptedFavorite struct {
	favoritev1connect.FavoriteServiceClient
	add    *favoritev1.AddResponse
	addErr error
	rem    *favoritev1.RemoveResponse
	remErr error
}

func (f *scriptedFavorite) Add(context.Context, *connect.Request[favoritev1.AddRequest]) (*connect.Response[favoritev1.AddResponse], error) {
	if f.addErr != nil {
		return nil, f.addErr
	}
	return connect.NewResponse(f.add), nil
}

func (f *scriptedFavorite) Remove(context.Context, *connect.Request[favoritev1.RemoveRequest]) (*connect.Response[favoritev1.RemoveResponse], error) {
	if f.remErr != nil {
		return nil, f.remErr
	}
	return connect.NewResponse(f.rem), nil
}

func v1Add(h *Handler) (api.AddFavoriteResponseObject, error) {
	return h.AddFavorite(context.Background(), api.AddFavoriteRequestObject{Body: &api.AddFavoriteJSONRequestBody{MediaType: "anime", MediaId: 1}})
}

func v1Remove(h *Handler) (api.RemoveFavoriteResponseObject, error) {
	return h.RemoveFavorite(context.Background(), api.RemoveFavoriteRequestObject{Body: &api.RemoveFavoriteJSONRequestBody{MediaType: "anime", MediaId: 1}})
}

func wantConnectErr(t *testing.T, name string, err error, code connect.Code, msg string) {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != code || ce.Message() != msg {
		t.Errorf("%s: 应为 %v %q, 实际 %v", name, code, msg, err)
	}
}

// v1 的对外行为不随下游幂等化改变: 重复收藏仍是 409 already_exists「已收藏, 不可重复添加」,
// 取消不存在的收藏仍是 404 not_found「收藏不存在」。
// 新版下游用布尔字段说明「没有改动」, 旧版下游 (滚动发布期间) 仍回 AlreadyExists / NotFound —— 两种都要映射到同一结果。
func Test收藏v1_重复操作的对外结果不变(t *testing.T) {
	for name, f := range map[string]*scriptedFavorite{
		"新版下游": {
			add: &favoritev1.AddResponse{Status: &favoritev1.FavoriteStatus{Status: "added", IsFavorited: true}, AlreadyFavorited: true},
			rem: &favoritev1.RemoveResponse{Status: &favoritev1.FavoriteStatus{Status: "removed"}, NotFavorited: true},
		},
		"旧版下游": {
			addErr: connect.NewError(connect.CodeAlreadyExists, errors.New("已收藏, 不可重复添加")),
			remErr: connect.NewError(connect.CodeNotFound, errors.New("收藏不存在")),
		},
	} {
		h := NewHandler(f)
		_, err := v1Add(h)
		wantConnectErr(t, name+" 重复收藏", err, connect.CodeAlreadyExists, "已收藏, 不可重复添加")
		_, err = v1Remove(h)
		wantConnectErr(t, name+" 取消不存在的收藏", err, connect.CodeNotFound, "收藏不存在")
	}

	// 对照: 真正改动了的收藏 / 取消照常 200 带状态体
	h := NewHandler(&scriptedFavorite{
		add: &favoritev1.AddResponse{Status: &favoritev1.FavoriteStatus{Status: "added", IsFavorited: true}},
		rem: &favoritev1.RemoveResponse{Status: &favoritev1.FavoriteStatus{Status: "removed"}},
	})
	if resp, err := v1Add(h); err != nil {
		t.Fatalf("首次收藏应 200, 实际 %v", err)
	} else if got := resp.(api.AddFavorite200JSONResponse); !got.IsFavorited || got.Status == nil || *got.Status != "added" {
		t.Fatalf("首次收藏的响应体不对: %+v", got)
	}
	if resp, err := v1Remove(h); err != nil {
		t.Fatalf("首次取消应 200, 实际 %v", err)
	} else if got := resp.(api.RemoveFavorite200JSONResponse); got.IsFavorited || got.Status == nil || *got.Status != "removed" {
		t.Fatalf("首次取消的响应体不对: %+v", got)
	}
}
