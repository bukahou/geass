package detail

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
	"github.com/bukahou/geass/pkg/identity"
)

type datedClip struct {
	clipv1connect.ClipServiceClient
}

func (datedClip) GetByID(context.Context, *connect.Request[clipv1.GetByIDRequest]) (*connect.Response[clipv1.GetByIDResponse], error) {
	return connect.NewResponse(&clipv1.GetByIDResponse{Detail: &clipv1.ClipDetail{Clip: &clipv1.Clip{Id: 1, TotalEpisodes: 2, ReleaseDate: tsJST(2020, 5, 1)}}}), nil
}

type datedThreed struct {
	threedv1connect.ThreedServiceClient
}

func (datedThreed) GetByID(context.Context, *connect.Request[threedv1.GetByIDRequest]) (*connect.Response[threedv1.GetByIDResponse], error) {
	return connect.NewResponse(&threedv1.GetByIDResponse{Detail: &threedv1.ThreedDetail{Threed: &threedv1.Threed{Id: 1, ReleaseDate: tsJST(2020, 5, 1)}}}), nil
}

type adultPerms struct{}

func (adultPerms) GetPermissions(context.Context, string) ([]string, bool, error) {
	return []string{shared.PermContentAdult}, true, nil
}

// 作品页: 发布日不可靠的类型 (短剧) 在 releaseDate、卡片、资料行里都不出现; 对照: 3D 三处都有。
func Test详情_发布日不可靠的类型哪里都不给(t *testing.T) {
	header := http.Header{}
	header.Set(identity.HeaderUserID, "u1")
	ctx := shared.WithPermissions(context.Background(), header, adultPerms{})
	h := &Handler{media: &client.MediaClients{Clip: datedClip{}, Threed: datedThreed{}}}
	for mt, dated := range map[api.MediaType]bool{api.MediaTypeClip: false, api.MediaTypeThreed: true} {
		r, err := h.GetMediaDetail(ctx, api.GetMediaDetailRequestObject{MediaType: mt, Id: 1})
		if err != nil {
			t.Fatal(err)
		}
		d := api.MediaDetail(r.(api.GetMediaDetail200JSONResponse))
		row := false
		if d.Info != nil {
			for _, x := range *d.Info {
				row = row || x.Kind == api.DetailInfoKindDate
			}
		}
		for name, got := range map[string]bool{"releaseDate": d.ReleaseDate != nil, "card.year": d.Card.Year != nil, "card.releaseDate": d.Card.ReleaseDate != nil, "资料行": row} {
			if got != dated {
				t.Errorf("%s 的 %s: 有没有应为 %v, 实际 %v", mt, name, dated, got)
			}
		}
	}
}
