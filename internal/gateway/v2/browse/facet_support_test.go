package browse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/gen/media/album/v1/albumv1connect"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	"github.com/bukahou/geass/gen/media/av/v1/avv1connect"
	"github.com/bukahou/geass/gen/media/clip/v1/clipv1connect"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	"github.com/bukahou/geass/gen/media/tag/v1/tagv1connect"
	"github.com/bukahou/geass/gen/media/threed/v1/threedv1connect"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// unimplementedMedia 起一个「所有 media RPC 都回 unimplemented」的真 connect 服务端。
//
// ⭐ 用它区分两种拒绝: 请求真的打到了下游 → unimplemented; 在网关就被拒 → invalid_argument。
// 比逐个 RPC 写 fake 可靠 —— 新加的 RPC 不需要任何测试代码就被覆盖到。
func unimplementedMedia(t *testing.T) *client.MediaClients {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(animev1connect.NewAnimeServiceHandler(animev1connect.UnimplementedAnimeServiceHandler{}))
	mux.Handle(dramav1connect.NewDramaServiceHandler(dramav1connect.UnimplementedDramaServiceHandler{}))
	mux.Handle(moviev1connect.NewMovieServiceHandler(moviev1connect.UnimplementedMovieServiceHandler{}))
	mux.Handle(avv1connect.NewAVServiceHandler(avv1connect.UnimplementedAVServiceHandler{}))
	mux.Handle(uraanimev1connect.NewUraAnimeServiceHandler(uraanimev1connect.UnimplementedUraAnimeServiceHandler{}))
	mux.Handle(threedv1connect.NewThreedServiceHandler(threedv1connect.UnimplementedThreedServiceHandler{}))
	mux.Handle(clipv1connect.NewClipServiceHandler(clipv1connect.UnimplementedClipServiceHandler{}))
	mux.Handle(voicev1connect.NewVoiceServiceHandler(voicev1connect.UnimplementedVoiceServiceHandler{}))
	mux.Handle(musicv1connect.NewMusicServiceHandler(musicv1connect.UnimplementedMusicServiceHandler{}))
	mux.Handle(tagv1connect.NewTagServiceHandler(tagv1connect.UnimplementedTagServiceHandler{}))
	mux.Handle(albumv1connect.NewAlbumServiceHandler(albumv1connect.UnimplementedAlbumServiceHandler{}))
	// 网关的下游 client 走 h2c (明文 HTTP/2), 测试服务端也要开着它。
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return client.NewMediaClients(srv.URL)
}

var allMediaTypes = []api.MediaType{
	api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum, api.MediaTypeSong,
	api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice,
}

var allFacetFields = []api.FacetField{
	api.FacetFieldActor, api.FacetFieldActress, api.FacetFieldArtist, api.FacetFieldCategory,
	api.FacetFieldCountry, api.FacetFieldDirector, api.FacetFieldMaker, api.FacetFieldSeason,
	api.FacetFieldSeries, api.FacetFieldStudio, api.FacetFieldTag, api.FacetFieldAuthor,
}

// ⭐⭐ shared 里那张「by-facet 支持哪些组合」的表与 fetchFacet 的路由表必须一一对应 ——
// 详情页据那张表决定哪些行 / 哪些人可点, 表说能点而路由表不认, 就是一个点了就 400 的链接。
//
//	表里的每个组合: fetchFacet 必须真的去取数 (打到下游 → unimplemented)
//	表外的每个组合: 必须在网关就 400 (invalid_argument), ⛔ 不打下游
//
// 两个方向都断言, 少写一边 case 或表里多一项都会失败。value 用 "1" 让 tag 维度也能解析。
func Test筛选维度表_与路由表一一对应(t *testing.T) {
	h := &Handler{media: unimplementedMedia(t)}
	supported := 0
	for _, mt := range allMediaTypes {
		for _, f := range allFacetFields {
			_, err := h.fetchFacet(adultCtx(), mt, f, "1", nil, noAlbumGroup, 1, 10)
			got := connect.CodeOf(err)
			if shared.FacetSupported(mt, f) {
				supported++
				if got != connect.CodeUnimplemented {
					t.Errorf("表里有 %s+%s, 但 fetchFacet 没有去取数 (码 %s, err %v)", mt, f, got, err)
				}
				continue
			}
			if got != connect.CodeInvalidArgument {
				t.Errorf("表里没有 %s+%s, fetchFacet 却没有 400 (码 %s)", mt, f, got)
			}
		}
	}
	// 阳性对照: 表确实有内容, 上面的循环不是在空表上空转。
	if supported != len(shared.SupportedFacetCombos()) || supported < 20 {
		t.Fatalf("表里应有 20 个以上组合且都被遍历到, 实际遍历 %d / 表 %d", supported, len(shared.SupportedFacetCombos()))
	}
}

// ⭐ top-facets 的每个图块都要点得进 by-facet: 凡是 ListTopFacetValues 不 400 的组合, 必须在那张表里。
// 阳性对照: anime+studio、movie+director 与私密类型 privateFacetDims 里的组合确实打到了下游 (unimplemented), 不是全都被拒。
func Test排名维度_每个都能点进byFacet(t *testing.T) {
	h := &Handler{media: unimplementedMedia(t)}
	reached := 0
	for _, mt := range allMediaTypes {
		for _, f := range allFacetFields {
			_, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{
				MediaType: mt, Params: api.ListTopFacetValuesParams{Field: f}})
			switch connect.CodeOf(err) {
			case connect.CodeInvalidArgument:
				continue
			case connect.CodeUnimplemented:
			default:
				t.Fatalf("%s+%s: 只该是 400 或打到下游 (unimplemented), 实际 %v", mt, f, err)
			}
			reached++
			if !shared.FacetSupported(mt, f) {
				t.Errorf("%s+%s 有排名, 但 by-facet 不支持 —— 图块点了会 400", mt, f)
			}
		}
	}
	want := 2
	for _, fields := range privateFacetDims {
		want += len(fields)
	}
	if reached != want {
		t.Fatalf("应有 %d 个排名维度打到下游 (anime+studio、movie+director 与 privateFacetDims), 实际 %d 个", want, reached)
	}
}

// ⭐ 新端点的顺序: 门禁先于类型判断 (与其它 {mediaType} 端点同一个顺序)。
// 无权者问成人类型 → 403; 有权者问同一个 (不支持的) 类型 → 400。media 为 nil: 一旦打下游就 panic。
// 用 voice: 它是成人类型, 且没有评分、发行年份、图, 也没有厂牌维度 —— 每个端点都该 400。
func Test新端点_门禁先于类型判断(t *testing.T) {
	h := &Handler{}
	noAdult := shared.WithPermissionSet(context.Background())
	calls := map[string]func(ctx context.Context) error{
		"rated": func(ctx context.Context) error {
			_, err := h.ListRatedByType(ctx, api.ListRatedByTypeRequestObject{MediaType: api.MediaTypeVoice})
			return err
		},
		"years": func(ctx context.Context) error {
			_, err := h.ListYearCounts(ctx, api.ListYearCountsRequestObject{MediaType: api.MediaTypeVoice})
			return err
		},
		"top-facets": func(ctx context.Context) error {
			_, err := h.ListTopFacetValues(ctx, api.ListTopFacetValuesRequestObject{
				MediaType: api.MediaTypeVoice, Params: api.ListTopFacetValuesParams{Field: api.FacetFieldMaker}})
			return err
		},
		"spotlight": func(ctx context.Context) error {
			_, err := h.GetSpotlight(ctx, api.GetSpotlightRequestObject{MediaType: api.MediaTypeVoice})
			return err
		},
		"facet-summary": func(ctx context.Context) error {
			_, err := h.GetFacetSummary(ctx, api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
				MediaType: api.MediaTypeVoice, Field: api.FacetFieldMaker, Value: "x"}})
			return err
		},
	}
	for name, call := range calls {
		if got := code(t, call(noAdult)); got != connect.CodePermissionDenied {
			t.Errorf("%s: 无权者应 403, 实际 %s", name, got)
		}
		if got := code(t, call(adultCtx())); got != connect.CodeInvalidArgument {
			t.Errorf("%s: 有权者问不支持的类型应 400, 实际 %s", name, got)
		}
	}
}

// 公开类型里不支持的也 400 (album / song / voice 没有评分、年份统计、代表作)。
func Test新端点_不支持的公开类型400(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{api.MediaTypeAlbum, api.MediaTypeSong} {
		if _, err := h.ListRatedByType(context.Background(), api.ListRatedByTypeRequestObject{MediaType: mt}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("rated %s 应 400, 实际 %v", mt, err)
		}
		if _, err := h.ListYearCounts(context.Background(), api.ListYearCountsRequestObject{MediaType: mt}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("years %s 应 400, 实际 %v", mt, err)
		}
		if _, err := h.GetSpotlight(context.Background(), api.GetSpotlightRequestObject{MediaType: mt}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("spotlight %s 应 400, 实际 %v", mt, err)
		}
	}
}
