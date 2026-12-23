package library

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// animeOf / dramaOf 按编号取卡片的假下游: err 非空 = 取失败; 否则只认得编号 1 (其余 = 作品已删)。
type animeOf struct {
	animev1connect.AnimeServiceClient
	err error
}

func (f animeOf) ListByIDs(_ context.Context, r *connect.Request[animev1.ListByIDsRequest]) (*connect.Response[animev1.ListByIDsResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	out := &animev1.ListByIDsResponse{}
	for _, id := range r.Msg.GetIds() {
		if id == 1 {
			out.Items = append(out.Items, &animev1.Anime{Id: id})
		}
	}
	return connect.NewResponse(out), nil
}

type dramaOf struct {
	dramav1connect.DramaServiceClient
	err error
}

func (f dramaOf) ListByIDs(context.Context, *connect.Request[dramav1.ListByIDsRequest]) (*connect.Response[dramav1.ListByIDsResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&dramav1.ListByIDsResponse{}), nil
}

// fixedLibrary 「在追 / 更新 / 片单」里都是同样几个坐标。
type fixedLibrary struct {
	libraryv1connect.LibraryServiceClient
	refs []*libraryv1.MediaRef
}

func (f fixedLibrary) ListFollows(context.Context, *connect.Request[libraryv1.ListFollowsRequest]) (*connect.Response[libraryv1.ListFollowsResponse], error) {
	out := &libraryv1.ListFollowsResponse{Total: int64(len(f.refs))}
	for _, r := range f.refs {
		out.Items = append(out.Items, &libraryv1.Follow{Media: r})
	}
	return connect.NewResponse(out), nil
}

func (f fixedLibrary) ListFollowUpdates(context.Context, *connect.Request[libraryv1.ListFollowUpdatesRequest]) (*connect.Response[libraryv1.ListFollowUpdatesResponse], error) {
	out := &libraryv1.ListFollowUpdatesResponse{}
	for _, r := range f.refs {
		out.Items = append(out.Items, &libraryv1.FollowUpdate{Media: r, LatestEpisode: 3, NewEpisodes: 3})
	}
	return connect.NewResponse(out), nil
}

func (f fixedLibrary) GetCollection(context.Context, *connect.Request[libraryv1.GetCollectionRequest]) (*connect.Response[libraryv1.GetCollectionResponse], error) {
	return connect.NewResponse(&libraryv1.GetCollectionResponse{
		Collection: &libraryv1.Collection{Id: 1, Name: "片单", ItemCount: int32(len(f.refs))}, Items: f.refs}), nil
}

// ⭐ 里面有东西、只是卡片没取到时, 不能答成空列表 (「你一部都没在追」「没有更新」「片单是空的」)。
func Test我的片库_卡片取失败不答成空(t *testing.T) {
	refs := []*libraryv1.MediaRef{{MediaType: "anime", MediaId: 1}, {MediaType: "drama", MediaId: 9}}
	lists := map[string]func(*Handler) (int, error){
		"在追": func(h *Handler) (int, error) {
			r, err := h.ListFollows(context.Background(), api.ListFollowsRequestObject{})
			if err != nil {
				return 0, err
			}
			return len(r.(api.ListFollows200JSONResponse).Items), nil
		},
		"更新了": func(h *Handler) (int, error) {
			r, err := h.ListUpdates(context.Background(), api.ListUpdatesRequestObject{})
			if err != nil {
				return 0, err
			}
			return len(r.(api.ListUpdates200JSONResponse).Items), nil
		},
		"片单成员": func(h *Handler) (int, error) {
			r, err := h.GetCollection(context.Background(), api.GetCollectionRequestObject{Id: 1})
			if err != nil {
				return 0, err
			}
			return len(r.(api.GetCollection200JSONResponse).Items), nil
		},
	}
	down := connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
	for name, list := range lists {
		t.Run(name, func(t *testing.T) {
			on := func(refs []*libraryv1.MediaRef, animeErr, dramaErr error) (int, error) {
				return list(NewHandler(fixedLibrary{refs: refs}, &client.MediaClients{Anime: animeOf{err: animeErr}, Drama: dramaOf{err: dramaErr}}))
			}
			if n, err := on(refs, down, down); connect.CodeOf(err) != connect.CodeUnavailable {
				t.Errorf("卡片全都取失败应返回 unavailable, 实际 %d 条 err=%v", n, err)
			}
			if n, err := on(refs, nil, down); err != nil || n != 1 {
				t.Errorf("只有一类取失败: 其余照出, 实际 %d 条 err=%v", n, err)
			}
			if n, err := on(refs[1:], nil, nil); err != nil || n != 0 {
				t.Errorf("对照: 作品已删 (查成了, 没有) 照旧跳过, 实际 %d 条 err=%v", n, err)
			}
			if n, err := on(nil, down, down); err != nil || n != 0 {
				t.Errorf("对照: 本来就是空的照旧答空, 实际 %d 条 err=%v", n, err)
			}
		})
	}
}
