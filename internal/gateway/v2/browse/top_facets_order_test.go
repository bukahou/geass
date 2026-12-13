package browse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/gen/media/uraanime/v1/uraanimev1connect"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/gen/media/voice/v1/voicev1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// jstDay 某一天 JST 00:00 (下游读 DATE 列得到的那种值)。
func jstDay(y int, m time.Month, d int) *timestamppb.Timestamp {
	return timestamppb.New(time.Date(y, m, d, 0, 0, 0, 0, shared.SiteZone))
}

// orderedUraanime 两种顺序各给一份 total 个系列的列表 (下游定义的全序), 记下收到的顺序。
// latest 的列表与 count 的列表顺序不同 (倒过来), 翻页时拿错游标就会翻到另一份。
type orderedUraanime struct {
	uraanimev1connect.UraAnimeServiceClient
	total int
	got   *[]facetv1.FacetOrder
}

func (f orderedUraanime) ListFacetStats(_ context.Context, r *connect.Request[uraanimev1.ListFacetStatsRequest]) (*connect.Response[uraanimev1.ListFacetStatsResponse], error) {
	*f.got = append(*f.got, r.Msg.GetOrder())
	n := f.total
	if l := int(r.Msg.GetLimit()); l > 0 && l < n {
		n = l
	}
	items := make([]*facetv1.FacetStat, 0, n)
	for i := 0; i < n; i++ {
		v := fmt.Sprintf("s%03d", i)
		if r.Msg.GetOrder() == facetv1.FacetOrder_FACET_ORDER_LATEST {
			v = fmt.Sprintf("s%03d", f.total-1-i)
		}
		items = append(items, &facetv1.FacetStat{Value: v, Count: 1, LatestAt: jstDay(2026, 11, 27)})
	}
	return connect.NewResponse(&uraanimev1.ListFacetStatsResponse{Items: items}), nil
}

func topFacetsPage(t *testing.T, h *Handler, mt api.MediaType, field api.FacetField, p api.ListTopFacetValuesParams) (api.ListTopFacetValues200JSONResponse, error) {
	t.Helper()
	p.Field = field
	resp, err := h.ListTopFacetValues(adultCtx(), api.ListTopFacetValuesRequestObject{MediaType: mt, Params: p})
	if err != nil {
		return api.ListTopFacetValues200JSONResponse{}, err
	}
	return resp.(api.ListTopFacetValues200JSONResponse), nil
}

// 不带 order = 部数 (交给下游 COUNT); latest → LATEST; 两种都给同一份顺序清单 (第一个是默认, 叫法由这里给)。
func Test排名顺序_参数与清单(t *testing.T) {
	var got []facetv1.FacetOrder
	h := &Handler{media: &client.MediaClients{UraAnime: orderedUraanime{total: 3, got: &got}}}
	latest := api.FacetOrderLatest
	count := api.FacetOrderCount
	wantOrders := []api.FacetOrderOption{{Key: api.FacetOrderCount, Label: "部数最多"}, {Key: api.FacetOrderLatest, Label: "最近更新"}}
	for _, o := range []*api.FacetOrder{nil, &count, &latest} {
		p, err := topFacetsPage(t, h, api.MediaTypeUraanime, api.FacetFieldSeries, api.ListTopFacetValuesParams{Order: o})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(p.Orders, wantOrders) || p.MeasureWord != "部" {
			t.Fatalf("orders 应为 %v、量词「部」, 实际 %v %q", wantOrders, p.Orders, p.MeasureWord)
		}
		if p.Items[0].LatestDate == nil || *p.Items[0].LatestDate != "2026-11-27" {
			t.Fatalf("latestDate 应按 JST 取日期 2026-11-27, 实际 %v", p.Items[0].LatestDate)
		}
	}
	want := []facetv1.FacetOrder{facetv1.FacetOrder_FACET_ORDER_COUNT, facetv1.FacetOrder_FACET_ORDER_COUNT, facetv1.FacetOrder_FACET_ORDER_LATEST}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("交给下游的顺序应为 %v, 实际 %v", want, got)
	}
	bad := api.FacetOrder("oldest")
	if _, err := topFacetsPage(t, h, api.MediaTypeUraanime, api.FacetFieldSeries, api.ListTopFacetValuesParams{Order: &bad}); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("不认识的 order 应 400, 实际 %v", err)
	}
	if len(got) != 3 {
		t.Fatal("不认识的 order 不该打下游")
	}
}

// 最近更新按 nextCursor 一页页取能取全、不重不漏、顺序与下游一致; 换 limit 照样续得上 (按 offset 切片)。
func Test排名顺序_最近更新翻页取全(t *testing.T) {
	var got []facetv1.FacetOrder
	h := &Handler{media: &client.MediaClients{UraAnime: orderedUraanime{total: 25, got: &got}}}
	latest := api.FacetOrderLatest
	var (
		values []string
		cursor *string
	)
	for i, limit := range []int{10, 10, 7, 10} {
		l := limit
		p, err := topFacetsPage(t, h, api.MediaTypeUraanime, api.FacetFieldSeries, api.ListTopFacetValuesParams{Order: &latest, Limit: &l, Cursor: cursor})
		if err != nil {
			t.Fatalf("第 %d 页: %v", i+1, err)
		}
		for _, x := range p.Items {
			values = append(values, x.Value)
		}
		if p.NextCursor == nil {
			break
		}
		cursor = p.NextCursor
	}
	if len(values) != 25 || values[0] != "s024" || values[24] != "s000" {
		t.Fatalf("应按最近更新取全 25 个 (s024 → s000), 实际 %d 个 %v", len(values), values)
	}
	seen := map[string]bool{}
	for _, v := range values {
		if seen[v] {
			t.Fatalf("%s 重复", v)
		}
		seen[v] = true
	}
}

// 游标分顺序: 一种顺序的游标拿到另一种顺序 (或另一个维度) 上 → 400; 默认顺序的游标格式与加 order 之前相同。
func Test排名顺序_游标不跨顺序(t *testing.T) {
	var got []facetv1.FacetOrder
	h := &Handler{media: &client.MediaClients{UraAnime: orderedUraanime{total: 25, got: &got}}}
	latest := api.FacetOrderLatest
	count := api.FacetOrderCount
	ten := 10
	first := func(o *api.FacetOrder, field api.FacetField) string {
		t.Helper()
		p, err := topFacetsPage(t, h, api.MediaTypeUraanime, field, api.ListTopFacetValuesParams{Order: o, Limit: &ten})
		if err != nil || p.NextCursor == nil {
			t.Fatalf("第一页应有 nextCursor: %v", err)
		}
		return *p.NextCursor
	}
	countCursor := first(nil, api.FacetFieldSeries)
	latestCursor := first(&latest, api.FacetFieldSeries)
	if countCursor != shared.EncodeOffsetCursor(10) {
		t.Fatalf("默认顺序的游标应与加 order 之前逐字相同, 实际 %q", countCursor)
	}
	if latestCursor == countCursor {
		t.Fatal("两种顺序的游标不该相同")
	}
	makerLatest := first(&latest, api.FacetFieldMaker)
	for name, c := range map[string]struct {
		order  *api.FacetOrder
		field  api.FacetField
		cursor string
	}{
		"部数的游标用在最近更新":      {&latest, api.FacetFieldSeries, countCursor},
		"最近更新的游标用在部数 (不带)": {nil, api.FacetFieldSeries, latestCursor},
		"最近更新的游标用在部数 (显式)": {&count, api.FacetFieldSeries, latestCursor},
		"别的维度的最近更新游标":      {&latest, api.FacetFieldSeries, makerLatest},
		"最近更新收到坏游标":        {&latest, api.FacetFieldSeries, "%%%"},
	} {
		cur := c.cursor
		if _, err := topFacetsPage(t, h, api.MediaTypeUraanime, c.field, api.ListTopFacetValuesParams{Order: c.order, Limit: &ten, Cursor: &cur}); code(t, err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应 400, 实际 %v", name, err)
		}
	}
	// 阳性对照: 同一顺序、同一维度的游标续得上; 默认顺序收到坏游标仍是从头开始 (与加 order 之前相同)。
	for name, c := range map[string]struct {
		order  *api.FacetOrder
		cursor string
		first  string
	}{
		"最近更新续页": {&latest, latestCursor, "s014"},
		"部数续页":   {nil, countCursor, "s010"},
		"部数坏游标":  {nil, "%%%", "s000"},
	} {
		cur := c.cursor
		p, err := topFacetsPage(t, h, api.MediaTypeUraanime, api.FacetFieldSeries, api.ListTopFacetValuesParams{Order: c.order, Limit: &ten, Cursor: &cur})
		if err != nil || len(p.Items) == 0 || p.Items[0].Value != c.first {
			t.Errorf("%s: 应从 %s 开始, 实际 %v %v", name, c.first, p.Items, err)
		}
	}
}

// 默认顺序的游标里没有顺序标记 (与加 order 之前逐字节相同), 最近更新的游标带摘要 —— 直接看游标内容。
func Test排名顺序_游标内容(t *testing.T) {
	decode := func(c string) map[string]any {
		b, err := base64.RawURLEncoding.DecodeString(c)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	c := topFacetCursors(api.MediaTypeAv, api.FacetFieldActress, "", facetOrders[0])
	if m := decode(c.encode(8)); len(m) != 1 || m["o"] != float64(8) {
		t.Fatalf("默认顺序的游标应只有 offset, 实际 %v", m)
	}
	l := topFacetCursors(api.MediaTypeAv, api.FacetFieldActress, "", facetOrders[1])
	if m := decode(l.encode(8)); m["o"] != float64(8) || m["q"] == nil {
		t.Fatalf("最近更新的游标应带摘要, 实际 %v", m)
	}
	if c.encode(0) != "" || l.encode(0) != "" {
		t.Fatal("没有下一页时不给游标")
	}
}

// recordingVoice 记下作者排名收到的类型与顺序。
type recordingVoice struct {
	voicev1connect.VoiceServiceClient
	got **voicev1.ListFacetStatsRequest
}

func (f recordingVoice) ListFacetStats(_ context.Context, r *connect.Request[voicev1.ListFacetStatsRequest]) (*connect.Response[voicev1.ListFacetStatsResponse], error) {
	*f.got = r.Msg
	return connect.NewResponse(&voicev1.ListFacetStatsResponse{Items: []*facetv1.FacetStat{{Value: "小烟", Count: 6, LatestAt: jstDay(2026, 12, 1)}, {Value: "小琳", Count: 2}}}), nil
}

// voice 作者: voiceType 与最近更新叠加, 两个都交给下游; 没有日期的项不带 latestDate。
func Test排名顺序_音声作者带类型(t *testing.T) {
	var got *voicev1.ListFacetStatsRequest
	h := &Handler{media: &client.MediaClients{Voice: recordingVoice{got: &got}}}
	latest := api.FacetOrderLatest
	vt := api.VoiceTypeHanmai
	p, err := topFacetsPage(t, h, api.MediaTypeVoice, api.FacetFieldAuthor, api.ListTopFacetValuesParams{Order: &latest, VoiceType: &vt})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetVoiceType() != string(vt) || got.GetOrder() != facetv1.FacetOrder_FACET_ORDER_LATEST || got.GetDim() != facetv1.Dim_DIM_AUTHOR {
		t.Fatalf("下游应收到 voiceType=%s + LATEST + DIM_AUTHOR, 实际 %v", vt, got)
	}
	if p.Items[0].LatestDate == nil || *p.Items[0].LatestDate != "2026-12-01" || p.Items[1].LatestDate != nil {
		t.Fatalf("latestDate 应为 2026-12-01 / 省略, 实际 %v / %v", p.Items[0].LatestDate, p.Items[1].LatestDate)
	}
}

// recordingAnime 记下工作室排名收到的顺序。
type recordingAnime struct {
	animev1connect.AnimeServiceClient
	got *[]facetv1.FacetOrder
}

func (f recordingAnime) ListTopStudios(_ context.Context, r *connect.Request[animev1.ListTopStudiosRequest]) (*connect.Response[animev1.ListTopStudiosResponse], error) {
	*f.got = append(*f.got, r.Msg.GetOrder())
	return connect.NewResponse(&animev1.ListTopStudiosResponse{Items: []*animev1.StudioCount{
		{Studio: "MAPPA", Count: 3, LatestAt: jstDay(2026, 7, 10)}, {Studio: "Bones", Count: 1},
	}}), nil
}

// anime 工作室走 ListTopStudios: 顺序交给下游, 首播日映射成 latestDate。
func Test排名顺序_动画工作室(t *testing.T) {
	var got []facetv1.FacetOrder
	h := &Handler{media: &client.MediaClients{Anime: recordingAnime{got: &got}}}
	latest := api.FacetOrderLatest
	p, err := topFacetsPage(t, h, api.MediaTypeAnime, api.FacetFieldStudio, api.ListTopFacetValuesParams{Order: &latest})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != facetv1.FacetOrder_FACET_ORDER_LATEST {
		t.Fatalf("下游应收到 LATEST, 实际 %v", got)
	}
	if p.Items[0].LatestDate == nil || *p.Items[0].LatestDate != "2026-07-10" || p.Items[1].LatestDate != nil {
		t.Fatalf("latestDate 应为 2026-07-10 / 省略, 实际 %v / %v", p.Items[0].LatestDate, p.Items[1].LatestDate)
	}
}

// 筛选项的取值个数 (facetValueCount) 永远按部数取 —— 与 top-facets 默认顺序同一个下游调用。
func Test排名顺序_取值个数按部数(t *testing.T) {
	var got []facetv1.FacetOrder
	h := &Handler{media: &client.MediaClients{UraAnime: orderedUraanime{total: 5, got: &got}}}
	n, err := h.facetValueCount(context.Background(), api.MediaTypeUraanime, api.FacetFieldSeries)
	if err != nil || n != 5 {
		t.Fatalf("应数出 5 个, 实际 %d %v", n, err)
	}
	if len(got) != 1 || got[0] != facetv1.FacetOrder_FACET_ORDER_COUNT {
		t.Fatalf("取值个数应按部数取, 实际 %v", got)
	}
}

// 默认顺序的叫法与量词按类型 / 库: 一般「部数最多 · 部」, voice「集数最多 · 集」(不带 voiceType 也是集), 喊麦「首数最多 · 首」;
// 「最近更新」不变。量词与叫法同一来源 (shared.WorkMeasureWord)。
func Test排名顺序_叫法与量词按类型和库(t *testing.T) {
	var got *voicev1.ListFacetStatsRequest
	var gotOrders []facetv1.FacetOrder
	h := &Handler{media: &client.MediaClients{Voice: recordingVoice{got: &got}, UraAnime: orderedUraanime{total: 3, got: &gotOrders},
		Anime: recordingAnime{got: &gotOrders}}}
	hanmai, ad := api.VoiceTypeHanmai, api.VoiceTypeAudioDrama
	cases := []struct {
		name  string
		mt    api.MediaType
		field api.FacetField
		vt    *api.VoiceType
		mw    string
	}{
		{"里番系列", api.MediaTypeUraanime, api.FacetFieldSeries, nil, "部"},
		{"动画工作室", api.MediaTypeAnime, api.FacetFieldStudio, nil, "部"},
		{"音声系列 (不分库)", api.MediaTypeVoice, api.FacetFieldSeries, nil, "集"},
		{"音声作者 (不分库)", api.MediaTypeVoice, api.FacetFieldAuthor, nil, "集"},
		{"音声作者 · 剧情", api.MediaTypeVoice, api.FacetFieldAuthor, &ad, "集"},
		{"音声作者 · 喊麦", api.MediaTypeVoice, api.FacetFieldAuthor, &hanmai, "首"},
	}
	for _, c := range cases {
		p, err := topFacetsPage(t, h, c.mt, c.field, api.ListTopFacetValuesParams{VoiceType: c.vt})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want := []api.FacetOrderOption{{Key: api.FacetOrderCount, Label: c.mw + "数最多"}, {Key: api.FacetOrderLatest, Label: "最近更新"}}
		if p.MeasureWord != c.mw || !reflect.DeepEqual(p.Orders, want) {
			t.Errorf("%s: 应量词 %q、清单 %v, 实际 %q %v", c.name, c.mw, want, p.MeasureWord, p.Orders)
		}
	}
}
