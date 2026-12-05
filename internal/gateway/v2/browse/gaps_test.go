package browse

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 代表作的响应: 线上仍是一张卡 (MediaCard 的字段原样摊平), 只多一个可选的 stillUrls; 没有剧照时省略。
func Test代表作响应_卡片字段摊平并带剧照(t *testing.T) {
	b := "https://cdn/s1.jpg"
	stills := []string{"https://cdn/s1.jpg", "https://cdn/s2.jpg"}
	rec := httptest.NewRecorder()
	if err := (spotlightResponse{MediaCard: api.MediaCard{MediaType: api.MediaTypeAv, MediaId: 7, Title: "T", CoverUrl: "c", BackdropUrl: &b}, StillUrls: &stills}).VisitGetSpotlightResponse(rec); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || got["mediaId"] != float64(7) || got["title"] != "T" || got["backdropUrl"] != b {
		t.Fatalf("卡片字段应摊平在最外层, 实际 %d %v", rec.Code, got)
	}
	if s, ok := got["stillUrls"].([]any); !ok || len(s) != 2 {
		t.Fatalf("应带 stillUrls, 实际 %v", got["stillUrls"])
	}
	rec = httptest.NewRecorder()
	_ = spotlightResponse{MediaCard: api.MediaCard{MediaType: api.MediaTypeAnime, MediaId: 1, Title: "A", CoverUrl: "c"}}.VisitGetSpotlightResponse(rec)
	var bare map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &bare)
	if _, has := bare["stillUrls"]; has {
		t.Fatalf("没有剧照时省略 stillUrls, 实际 %v", bare)
	}
}

// 私密年份柱图: 年份升序且连续 (空年份各项为 0), 每年 counts 按 av → uraanime → threed 固定顺序, total 是各项之和。
func Test私密年份柱图_连续且顺序固定(t *testing.T) {
	got := yearStacks(map[api.MediaType][]api.YearCount{
		api.MediaTypeAv:     {{Year: 2019, Count: 2}, {Year: 2021, Count: 5}},
		api.MediaTypeThreed: {{Year: 2021, Count: 1}},
	})
	want := []api.YearStack{
		{Year: 2019, Total: 2, Counts: []api.TypeCount{{MediaType: api.MediaTypeAv, Count: 2}, {MediaType: api.MediaTypeUraanime}, {MediaType: api.MediaTypeThreed}}},
		{Year: 2020, Total: 0, Counts: []api.TypeCount{{MediaType: api.MediaTypeAv}, {MediaType: api.MediaTypeUraanime}, {MediaType: api.MediaTypeThreed}}},
		{Year: 2021, Total: 6, Counts: []api.TypeCount{{MediaType: api.MediaTypeAv, Count: 5}, {MediaType: api.MediaTypeUraanime}, {MediaType: api.MediaTypeThreed, Count: 1}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("柱图不符\ngot  %+v\nwant %+v", got, want)
	}
	if yearStacks(nil) != nil {
		t.Fatal("三类都没有数据时应省略")
	}
}

// 头部那一句的维度计数: 每个组合都必须在维度统计表里 (与 top-facets 同一口径), 且只给私密类型。
func Test头部维度计数_都在维度统计表里(t *testing.T) {
	for mt, fields := range privateFacetTotals {
		if !shared.IsAdultType(mt) {
			t.Errorf("%s 不是私密类型", mt)
		}
		for _, f := range fields {
			if _, ok := privateFacetDim(mt, f); !ok {
				t.Errorf("%s+%s 不在 privateFacetDims 里, 计数口径会与 top-facets 不一致", mt, f)
			}
		}
	}
}

// fakeVoiceAuthor 记下「其它音声」送下去的请求。
type fakeVoiceAuthor struct {
	voicev1connect.VoiceServiceClient
	got *voicev1.ListAuthorOthersRequest
}

func (f *fakeVoiceAuthor) ListAuthorOthers(_ context.Context, r *connect.Request[voicev1.ListAuthorOthersRequest]) (*connect.Response[voicev1.ListAuthorOthersResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&voicev1.ListAuthorOthersResponse{Page: &voicev1.Page{Items: []*voicev1.Voice{{Id: 3, Title: "x"}}, Total: 9}}), nil
}

// 「其它音声」: 无权者 403 且不打下游; 有权者按 id 与分页送下去, total 原样给。
func Test其它音声_门禁与总数(t *testing.T) {
	if _, err := (&Handler{}).ListVoiceAuthorWorks(shared.WithPermissionSet(context.Background()), api.ListVoiceAuthorWorksRequestObject{Id: 12}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("无权者应 403, 实际 %v", err)
	}
	v := &fakeVoiceAuthor{}
	limit := 8
	resp, err := (&Handler{media: &client.MediaClients{Voice: v}}).ListVoiceAuthorWorks(adultCtx(), api.ListVoiceAuthorWorksRequestObject{Id: 12, Params: api.ListVoiceAuthorWorksParams{Limit: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	out := resp.(api.ListVoiceAuthorWorks200JSONResponse)
	if v.got.GetId() != 12 || v.got.GetPageSize() != 8 || out.Total == nil || *out.Total != 9 || len(out.Items) != 1 {
		t.Fatalf("应按 id=12 每页 8 取, total=9, 实际 req=%+v resp=%+v", v.got, out)
	}
}
