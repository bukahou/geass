package library

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// recordingLib 记下 ListCollections 的请求, 回两条片单: 手建的带 contains_media, 内置的不带 (与 library 服务一致)。
type recordingLib struct {
	libraryv1connect.LibraryServiceClient
	got []*libraryv1.ListCollectionsRequest
}

func (r *recordingLib) ListCollections(_ context.Context, req *connect.Request[libraryv1.ListCollectionsRequest]) (*connect.Response[libraryv1.ListCollectionsResponse], error) {
	r.got = append(r.got, req.Msg)
	yes := true
	items := []*libraryv1.Collection{
		{Id: -2, Name: "在追", Kind: libraryv1.CollectionKind_COLLECTION_KIND_AUTO, AutoKey: "following"},
		{Id: 7, Name: "手建", Kind: libraryv1.CollectionKind_COLLECTION_KIND_MANUAL},
	}
	if req.Msg.GetContainsMedia() != nil {
		items[1].ContainsMedia = &yes
	}
	return connect.NewResponse(&libraryv1.ListCollectionsResponse{Items: items}), nil
}

func ptrMT(mt api.MediaType) *api.MediaType { return &mt }
func ptrID(id int64) *int64                 { return &id }

// 片单归属: 公开类型原样带下去 (翻成下游写法), 结果透传成 containsMedia; 内置片单不带。
func Test片单归属_公开类型透传(t *testing.T) {
	lib := &recordingLib{}
	h := &Handler{lib: lib}
	ctx := shared.WithPermissionSet(context.Background())

	resp, err := h.ListCollections(ctx, api.ListCollectionsRequestObject{Params: api.ListCollectionsParams{
		MediaType: ptrMT(api.MediaTypeAnime), MediaId: ptrID(42),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.got) != 1 {
		t.Fatalf("应调 library 一次, 实际 %d 次", len(lib.got))
	}
	m := lib.got[0].GetContainsMedia()
	if m == nil || m.GetMediaType() != "anime" || m.GetMediaId() != 42 {
		t.Errorf("归属查询应带 anime/42 下去, 实际 %+v", m)
	}
	// 同一个类型集合: 列表算的与归属查的是同一份公开类型
	for _, mt := range []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice} {
		if slices.Contains(lib.got[0].GetMediaTypes(), shared.DownstreamMediaType(mt)) {
			t.Errorf("片单的类型集合里不该有私密类型 %s", mt)
		}
	}
	items := resp.(api.ListCollections200JSONResponse).Items
	if items[0].ContainsMedia != nil {
		t.Errorf("内置片单不该带 containsMedia")
	}
	if items[1].ContainsMedia == nil || !*items[1].ContainsMedia {
		t.Errorf("手建片单的 containsMedia 应透传为 true, 实际 %v", items[1].ContainsMedia)
	}

	// 不带参数: 不查归属
	if _, err := h.ListCollections(ctx, api.ListCollectionsRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if lib.got[1].GetContainsMedia() != nil {
		t.Errorf("没带参数时不该查归属")
	}
}

// 私密类型: 400 且说明原因, ⛔ 不调下游 (不静默回 false); 只给一个参数也 400。
func Test片单归属_私密类型与半套参数拒绝(t *testing.T) {
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	for _, mt := range []api.MediaType{api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice} {
		lib := &recordingLib{}
		h := &Handler{lib: lib}
		_, err := h.ListCollections(ctx, api.ListCollectionsRequestObject{Params: api.ListCollectionsParams{
			MediaType: ptrMT(mt), MediaId: ptrID(1),
		}})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", mt, err)
			continue
		}
		var ce *connect.Error
		if !errors.As(err, &ce) || !strings.Contains(ce.Message(), "公开作品") {
			t.Errorf("%s: 错误信息应说明片单只展示公开作品, 实际 %v", mt, err)
		}
		if len(lib.got) != 0 {
			t.Errorf("%s: 被拒时不该调下游", mt)
		}
	}
	h := &Handler{lib: &recordingLib{}}
	for name, p := range map[string]api.ListCollectionsParams{
		"只给类型":  {MediaType: ptrMT(api.MediaTypeAnime)},
		"只给 id": {MediaId: ptrID(1)},
	} {
		if _, err := h.ListCollections(ctx, api.ListCollectionsRequestObject{Params: p}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
}
