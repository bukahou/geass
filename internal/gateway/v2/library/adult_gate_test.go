package library

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

type countingLib struct {
	libraryv1connect.LibraryServiceClient
	calls int
}

func (c *countingLib) Follow(context.Context, *connect.Request[libraryv1.FollowRequest]) (*connect.Response[libraryv1.FollowResponse], error) {
	c.calls++
	return connect.NewResponse(&libraryv1.FollowResponse{}), nil
}
func (c *countingLib) AddItem(context.Context, *connect.Request[libraryv1.AddItemRequest]) (*connect.Response[libraryv1.AddItemResponse], error) {
	c.calls++
	return connect.NewResponse(&libraryv1.AddItemResponse{}), nil
}

// 追番与加入片单: 无 content:adult 写成人类型一律 403 且不调下游; 有权限或公开类型照常写入。
func Test成人门禁_追番与加入片单(t *testing.T) {
	noPerm := shared.WithPermissionSet(context.Background())
	withPerm := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)

	calls := map[string]func(ctx context.Context, h *Handler, mt api.MediaType) error{
		"追番": func(ctx context.Context, h *Handler, mt api.MediaType) error {
			_, err := h.FollowMedia(ctx, api.FollowMediaRequestObject{MediaType: mt, Id: 1})
			return err
		},
		"加入片单": func(ctx context.Context, h *Handler, mt api.MediaType) error {
			_, err := h.AddCollectionItem(ctx, api.AddCollectionItemRequestObject{Id: 1, MediaType: mt, MediaId: 1})
			return err
		},
	}
	for name, run := range calls {
		lib := &countingLib{}
		h := &Handler{lib: lib}
		if err := run(noPerm, h, api.MediaTypeUraanime); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: 无权限写里番应 403, 实际 %v", name, err)
		}
		if lib.calls != 0 {
			t.Errorf("%s: 被拒时不该调下游, 实际 %d 次", name, lib.calls)
		}
		if err := run(withPerm, h, api.MediaTypeUraanime); err != nil {
			t.Errorf("%s: 有权限时应成功: %v", name, err)
		}
		if err := run(noPerm, h, api.MediaTypeAnime); err != nil {
			t.Errorf("%s: 公开类型应成功: %v", name, err)
		}
		if lib.calls != 2 {
			t.Errorf("%s: 有权限与公开类型两次都应调到下游, 实际 %d 次", name, lib.calls)
		}
	}
}
