package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// 下游按字符串降序给 (中文季名的字符串序 ≠ 时间序), 还混进一条认不出的写法。
type seasonsAnime struct {
	animev1connect.AnimeServiceClient
}

func (seasonsAnime) ListUsedSeasons(context.Context, *connect.Request[animev1.ListUsedSeasonsRequest]) (*connect.Response[animev1.ListUsedSeasonsResponse], error) {
	return connect.NewResponse(&animev1.ListUsedSeasonsResponse{Items: []*animev1.SeasonCount{
		{Season: "2026夏", Count: 10}, {Season: "2026春", Count: 22}, {Season: "2026冬", Count: 9},
		{Season: "2025秋", Count: 5}, {Season: "乱写", Count: 3},
	}}), nil
}

// ⭐ 每季作品数原样透传 (不再恒为 0); 顺序按真实时间新到旧; 认不出的季度跳过。
func Test季度清单_带作品数且按时间排(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Anime: seasonsAnime{}}}
	resp, err := h.ListAnimeSeasons(context.Background(), api.ListAnimeSeasonsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	items := resp.(api.ListAnimeSeasons200JSONResponse).Items
	type row struct {
		y int
		s api.Season
		n int
	}
	want := []row{{2026, api.SeasonSummer, 10}, {2026, api.SeasonSpring, 22}, {2026, api.SeasonWinter, 9}, {2025, api.SeasonAutumn, 5}}
	if len(items) != len(want) {
		t.Fatalf("应有 %d 个季度 (跳过认不出的), 实际 %+v", len(want), items)
	}
	for i, w := range want {
		if items[i].Year != w.y || items[i].Season != w.s || items[i].Count != w.n {
			t.Fatalf("第 %d 项应为 %+v, 实际 %+v", i, w, items[i])
		}
	}
}
