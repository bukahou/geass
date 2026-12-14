package browse

import (
	"context"
	"reflect"
	"testing"

	"connectrpc.com/connect"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// fakeVoiceSummary 回固定的维度说明, 记下送到下游的请求。
type fakeVoiceSummary struct {
	voicev1connect.VoiceServiceClient
	got  *voicev1.GetFacetSummaryRequest
	resp *facetv1.FacetSummary
}

func (f *fakeVoiceSummary) GetFacetSummary(_ context.Context, r *connect.Request[voicev1.GetFacetSummaryRequest]) (*connect.Response[voicev1.GetFacetSummaryResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&voicev1.GetFacetSummaryResponse{Summary: f.resp}), nil
}

// 音声作者的说明: count 原样, countParts = 下游按库拆开的件数配量词 (音声在前喊麦在后); 单库只有一段; 0 部是空数组。
func Test音声作者说明_按库拆开的计数段(t *testing.T) {
	ad, hm := api.VoiceTypeAudioDrama, api.VoiceTypeHanmai
	for _, c := range []struct {
		name  string
		resp  *facetv1.FacetSummary
		count int
		want  []api.VoiceCountPart
	}{
		{"跨库", &facetv1.FacetSummary{Count: 136, KindCounts: []*facetv1.NameCount{{Name: "audio_drama", Count: 9}, {Name: "hanmai", Count: 127}}},
			136, []api.VoiceCountPart{{VoiceType: ad, Count: 9, MeasureWord: "集"}, {VoiceType: hm, Count: 127, MeasureWord: "首"}}},
		{"只有喊麦", &facetv1.FacetSummary{Count: 2, KindCounts: []*facetv1.NameCount{{Name: "hanmai", Count: 2}}},
			2, []api.VoiceCountPart{{VoiceType: hm, Count: 2, MeasureWord: "首"}}},
		{"只有音声", &facetv1.FacetSummary{Count: 5, KindCounts: []*facetv1.NameCount{{Name: "audio_drama", Count: 5}}},
			5, []api.VoiceCountPart{{VoiceType: ad, Count: 5, MeasureWord: "集"}}},
		{"0 部", &facetv1.FacetSummary{}, 0, []api.VoiceCountPart{}},
	} {
		v := &fakeVoiceSummary{resp: c.resp}
		h := &Handler{media: &client.MediaClients{Voice: v}}
		resp, err := h.GetFacetSummary(adultCtx(), api.GetFacetSummaryRequestObject{Params: api.GetFacetSummaryParams{
			MediaType: api.MediaTypeVoice, Field: api.FacetFieldAuthor, Value: "小苮儿"}})
		if err != nil {
			t.Fatal(err)
		}
		out := api.FacetSummary(resp.(api.GetFacetSummary200JSONResponse))
		if out.Count != c.count || out.CountParts == nil || !reflect.DeepEqual(*out.CountParts, c.want) {
			t.Errorf("%s: 应 count=%d parts=%+v, 实际 count=%d parts=%+v", c.name, c.count, c.want, out.Count, out.CountParts)
		}
		if v.got.GetValue() != "小苮儿" || v.got.GetDim() != facetv1.Dim_DIM_AUTHOR {
			t.Errorf("%s: 下游应按作者 小苮儿 取 (不分库), 实际 %+v", c.name, v.got)
		}
	}
}

// 其它类型不给 countParts (契约: 仅 voice)。
func Test非音声说明_不给计数段(t *testing.T) {
	out := (&Handler{}).facetSummaryOf(context.Background(), api.MediaTypeAv, &facetv1.FacetSummary{Count: 3})
	if out.CountParts != nil {
		t.Fatalf("av 不该有 countParts, 实际 %+v", *out.CountParts)
	}
}
