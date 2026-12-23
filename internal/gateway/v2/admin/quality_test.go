package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/pkg/identity"
)

// fakeQuality 只实现画质三个 RPC, 并记下收到的请求。
type fakeQuality struct {
	adminv1connect.AdminServiceClient
	page      *adminv1.ListQualityResponse
	selection *adminv1.ListQualitySelectionResponse
	gotList   *adminv1.ListQualityRequest
	gotSelect *adminv1.ListQualitySelectionRequest
	gotMarks  *adminv1.SetQualityMarksRequest
	gotUser   string
	err       error
}

func (f *fakeQuality) ListQuality(_ context.Context, r *connect.Request[adminv1.ListQualityRequest]) (*connect.Response[adminv1.ListQualityResponse], error) {
	f.gotList = r.Msg
	return connect.NewResponse(f.page), f.err
}
func (f *fakeQuality) ListQualitySelection(_ context.Context, r *connect.Request[adminv1.ListQualitySelectionRequest]) (*connect.Response[adminv1.ListQualitySelectionResponse], error) {
	f.gotSelect = r.Msg
	return connect.NewResponse(f.selection), f.err
}
func (f *fakeQuality) SetQualityMarks(_ context.Context, r *connect.Request[adminv1.SetQualityMarksRequest]) (*connect.Response[adminv1.SetQualityMarksResponse], error) {
	f.gotMarks, f.gotUser = r.Msg, r.Header().Get(identity.HeaderUserID)
	return connect.NewResponse(&adminv1.SetQualityMarksResponse{Changed: 2, Unchanged: 1}), f.err
}

func listQuality(f *fakeQuality, p api.ListAdminQualityParams) (api.AdminQualityPage, error) {
	if f.page == nil {
		f.page = &adminv1.ListQualityResponse{}
	}
	resp, err := NewHandler(nil, f).ListAdminQuality(context.Background(), api.ListAdminQualityRequestObject{Params: p})
	if err != nil {
		return api.AdminQualityPage{}, err
	}
	return api.AdminQualityPage(resp.(api.ListAdminQuality200JSONResponse)), nil
}

// 条件原样下传, 默认值写进响应; 列表与选中全部翻出同一份条件。
func TestListAdminQuality_条件下传(t *testing.T) {
	for name, tc := range map[string]struct {
		params api.ListAdminQualityParams
		want   *adminv1.QualityFilter
		page   int32
	}{
		"什么都不给": {api.ListAdminQualityParams{}, &adminv1.QualityFilter{State: adminv1.QualityState_QUALITY_STATE_PENDING, Sort: adminv1.QualitySort_QUALITY_SORT_WORST}, 1},
		"全给": {
			api.ListAdminQualityParams{Type: ptr(api.MediaTypeUraanime), State: ptr(api.AdminQualityStateReplace), Low: ptr(api.AdminLowReasonBitrate),
				Line: ptr(int32(3000)), Sort: ptr(api.AdminQualitySortAddedAt), Page: ptr(int32(4))},
			&adminv1.QualityFilter{MediaType: "ura_anime", State: adminv1.QualityState_QUALITY_STATE_REPLACE, LowReason: adminv1.LowReason_LOW_REASON_BITRATE,
				BitrateLineK: ptr(int32(3000)), Sort: adminv1.QualitySort_QUALITY_SORT_ADDED_AT}, 4},
		"线写 0 也下传, 由下游拒绝": {api.ListAdminQualityParams{Line: ptr(int32(0))},
			&adminv1.QualityFilter{BitrateLineK: ptr(int32(0)), State: adminv1.QualityState_QUALITY_STATE_PENDING, Sort: adminv1.QualitySort_QUALITY_SORT_WORST}, 1},
	} {
		f := &fakeQuality{selection: &adminv1.ListQualitySelectionResponse{}}
		out, err := listQuality(f, tc.params)
		if err != nil || !proto.Equal(f.gotList, &adminv1.ListQualityRequest{Filter: tc.want, Page: tc.page}) || out.Page != tc.page {
			t.Errorf("%s: 列表下传 %v (%v), 页 %d", name, f.gotList, err, out.Page)
		}
		p := tc.params
		if _, err := NewHandler(nil, f).ListAdminQualitySelection(context.Background(), api.ListAdminQualitySelectionRequestObject{
			Params: api.ListAdminQualitySelectionParams{Type: p.Type, State: p.State, Low: p.Low, Line: p.Line, Sort: p.Sort},
		}); err != nil || !proto.Equal(f.gotSelect.GetFilter(), tc.want) {
			t.Errorf("%s: 选中全部下传 %v (%v)", name, f.gotSelect, err)
		}
	}
	// 每个取值都有对应, 一个都没漏
	for _, state := range []api.AdminQualityState{"pending", "replace", "accepted", "short", "unmeasured", "all"} {
		if out, err := listQuality(&fakeQuality{}, api.ListAdminQualityParams{State: &state}); err != nil || out.State != state {
			t.Errorf("%s: %v %v", state, out.State, err)
		}
	}
	for _, low := range []api.AdminLowReason{"sd", "hd", "bitrate", "audio"} {
		if _, err := listQuality(&fakeQuality{}, api.ListAdminQualityParams{Low: &low}); err != nil {
			t.Errorf("%s: %v", low, err)
		}
	}
	for _, sort := range []api.AdminQualitySort{"worst", "watchedSeconds", "addedAt"} {
		if out, err := listQuality(&fakeQuality{}, api.ListAdminQualityParams{Sort: &sort}); err != nil || out.Sort != sort {
			t.Errorf("%s: %v %v", sort, out.Sort, err)
		}
	}
}

func TestListAdminQuality_认不出的取值(t *testing.T) {
	for name, p := range map[string]api.ListAdminQualityParams{
		"类型":  {Type: ptr(api.MediaType("game"))},
		"歌曲":  {Type: ptr(api.MediaTypeSong)},
		"栏":   {State: ptr(api.AdminQualityState("todo"))},
		"空的栏": {State: ptr(api.AdminQualityState(""))},
		"清晰度": {Low: ptr(api.AdminLowReason("4k"))},
		"排序":  {Sort: ptr(api.AdminQualitySort("title"))},
		"页码":  {Page: ptr(int32(0))},
	} {
		f := &fakeQuality{}
		if _, err := listQuality(f, p); connect.CodeOf(err) != connect.CodeInvalidArgument || f.gotList != nil {
			t.Errorf("%s: 应直接 400, 实际 %v (下游收到 %v)", name, err, f.gotList)
		}
	}
}

func TestListAdminQuality_响应(t *testing.T) {
	f := &fakeQuality{page: &adminv1.ListQualityResponse{
		Total: 30, Selectable: 29, PageCount: 2, PageSize: 20, ReplaceTotal: 3, AudioLineK: 128, MarkLimit: 500,
		Overall: &adminv1.QualityTypeStat{Total: 20, Sd: 1, Hd: 2, LowBitrate: 3, LowAudio: 4, Unmeasured: 5},
		Types: []*adminv1.QualityTypeStat{
			{MediaType: "voice", Total: 9, LowAudio: 4}, {MediaType: "ura_anime", Total: 6, Sd: 1}, {MediaType: "anime", Total: 5},
		},
		Counts:      &adminv1.QualityStateCounts{Pending: 1, Replace: 2, Accepted: 3, Short: 4, Unmeasured: 5, All: 6},
		BitrateLine: &adminv1.BitrateLine{ValueK: 3000, DefaultK: 2000, MinK: 500, MaxK: 8000, StepK: 100},
		Works: []*adminv1.QualityListItem{
			{Work: &adminv1.Work{MediaType: "ura_anime", MediaId: 7, Title: "真实标题"}, Quality: &adminv1.WorkQuality{
				Measured: true, Clarity: "720p", LowReason: adminv1.LowReason_LOW_REASON_HD, Width: 1280, Height: 720, BitrateK: 4000, SourceBitrateK: ptr(int32(1655)),
				Seconds: 1000, NormalSeconds: 1000, Episodes: 1, Mark: adminv1.QualityMark_QUALITY_MARK_REPLACE, Notes: []string{"片源只有 1,655 k，转码时垫高了。"}}},
			{Work: &adminv1.Work{MediaType: "voice", MediaId: 8}, Quality: &adminv1.WorkQuality{Measured: true, Clarity: "音频", BitrateK: 320, Mark: adminv1.QualityMark_QUALITY_MARK_NONE}},
			{Work: &adminv1.Work{MediaType: "anime", MediaId: 9}, Quality: &adminv1.WorkQuality{Mark: adminv1.QualityMark_QUALITY_MARK_NONE}},
		},
	}}
	out, err := listQuality(f, api.ListAdminQualityParams{})
	if err != nil {
		t.Fatal(err)
	}
	// 码率低于线的把音频也算上; 合计与「够清楚」在这里算好
	if want := (api.AdminQualityStat{Total: 20, Sd: 1, Hd: 2, LowBitrate: 7, Low: 10, Good: 5, Unmeasured: 5}); out.Overall != want {
		t.Errorf("合计应为 %+v, 实际 %+v", want, out.Overall)
	}
	var types []string
	for _, s := range out.Types {
		types = append(types, string(s.MediaType)+map[bool]string{true: "*"}[s.Private])
	}
	if got := strings.Join(types, " "); got != "anime uraanime* voice*" {
		t.Errorf("各类按主站导航的次序、私密带标记, 实际 %s", got)
	}
	body, _ := json.Marshal(out)
	for _, want := range []string{
		`"counts":{"accepted":3,"all":6,"pending":1,"replace":2,"short":4,"unmeasured":5}`,
		`"bitrateLine":{"default":2000,"max":8000,"min":500,"step":100,"value":3000}`,
		`"private":true,"subtitle":"","title":"真实标题"`,
		`"quality":{"bitrateK":4000,"clarity":"720p","episodes":1,"height":720,"lowReason":"hd","mark":"replace","measured":true,"normalSeconds":1000,"notes":["片源只有 1,655 k，转码时垫高了。"],"seconds":1000,"sourceBitrateK":1655,"width":1280}`,
		`"quality":{"bitrateK":320,"clarity":"音频","episodes":0,"mark":"none","measured":true,"normalSeconds":0,"notes":[],"seconds":0}`, // 不偏低、没有画面的字段不给
		`"quality":{"mark":"none","measured":false,"notes":[]}`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("响应里应有 %s\n实际 %s", want, body)
		}
	}

	f.page.Works[0].Quality.LowReason = 99
	if _, err := listQuality(f, api.ListAdminQualityParams{}); err == nil {
		t.Error("不认识的偏低原因应报错, 不能悄悄丢掉")
	}
}

func TestListAdminQualitySelection_响应(t *testing.T) {
	f := &fakeQuality{selection: &adminv1.ListQualitySelectionResponse{Items: []*adminv1.QualitySelectionItem{
		{MediaType: "ura_anime", MediaId: 7, Title: "真实标题", Width: 1280, Height: 720, BitrateK: 900}, {MediaType: "voice", MediaId: 8, Title: "音声", BitrateK: 96},
	}}}
	resp, err := NewHandler(nil, f).ListAdminQualitySelection(context.Background(), api.ListAdminQualitySelectionRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(resp)
	if want := `{"items":[{"bitrateK":900,"height":720,"mediaId":7,"mediaType":"uraanime","title":"真实标题","width":1280},{"bitrateK":96,"mediaId":8,"mediaType":"voice","title":"音声"}]}`; string(body) != want {
		t.Errorf("应为 %s\n实际 %s", want, body)
	}
}

// 标记: 类型翻成下游的写法, 操作人透传网关注入的身份 (请求体里没有这一项); 取值不对直接 400, 下游收不到。
func TestSetAdminQualityMarks(t *testing.T) {
	set := func(f *fakeQuality, body string) (api.SetAdminQualityMarksResponseObject, error) {
		var in api.AdminQualityMarkRequest
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		header := http.Header{}
		header.Set(identity.HeaderUserID, "01a0ffff-0000-7000-8000-00000000f001")
		ctx := client.WithForwardedMetadata(context.Background(), header)
		return NewHandler(nil, f).SetAdminQualityMarks(ctx, api.SetAdminQualityMarksRequestObject{Body: &in})
	}
	f := &fakeQuality{}
	resp, err := set(f, `{"mark":"accepted","actorId":"别人","works":[{"mediaType":"uraanime","mediaId":7},{"mediaType":"voice","mediaId":8}]}`)
	want := &adminv1.SetQualityMarksRequest{Mark: adminv1.QualityMark_QUALITY_MARK_ACCEPTED, Works: []*adminv1.WorkRef{{MediaType: "ura_anime", MediaId: 7}, {MediaType: "voice", MediaId: 8}}}
	if err != nil || !proto.Equal(f.gotMarks, want) || f.gotUser != "01a0ffff-0000-7000-8000-00000000f001" {
		t.Errorf("下传 %v, 操作人 %q (%v)", f.gotMarks, f.gotUser, err)
	}
	if !reflect.DeepEqual(resp, api.SetAdminQualityMarks200JSONResponse{Changed: 2, Unchanged: 1}) {
		t.Errorf("响应 %+v", resp)
	}
	for name, body := range map[string]string{
		"没给标记":    `{"works":[{"mediaType":"av","mediaId":1}]}`,
		"不认识的标记":  `{"mark":"delete","works":[{"mediaType":"av","mediaId":1}]}`,
		"有一项类型不对": `{"mark":"replace","works":[{"mediaType":"av","mediaId":1},{"mediaType":"song","mediaId":1}]}`,
		"有一项没写类型": `{"mark":"replace","works":[{"mediaId":1}]}`,
	} {
		f := &fakeQuality{}
		if _, err := set(f, body); connect.CodeOf(err) != connect.CodeInvalidArgument || f.gotMarks != nil {
			t.Errorf("%s: 应直接 400, 实际 %v (下游收到 %v)", name, err, f.gotMarks)
		}
	}
	// 下游拒绝的原样交回 (400 点名 / 412 没有写权限), 不能变成成功
	denied := connect.NewError(connect.CodeFailedPrecondition, errors.New("没有写权限"))
	if _, err := set(&fakeQuality{err: denied}, `{"mark":"replace","works":[{"mediaType":"av","mediaId":1}]}`); !errors.Is(err, denied) {
		t.Errorf("应把下游的错误交回, 实际 %v", err)
	}
}

// 总览的两行: 类型翻成契约的写法, 没有的给空数组。
func TestOverview_画质两行(t *testing.T) {
	f := &fakeReport{overview: &adminv1.GetOverviewResponse{
		ShortWorks:      &adminv1.WorkTally{Total: 6},
		LowQualityWorks: &adminv1.WorkTally{Total: 5, ByType: []*adminv1.TypeCount{{MediaType: "ura_anime", Count: 3}, {MediaType: "av", Count: 2}}},
	}}
	body, _ := json.Marshal(getOverview(t, f).Quality)
	if want := `{"low":{"byType":[{"count":3,"mediaType":"uraanime"},{"count":2,"mediaType":"av"}],"total":5},"short":{"byType":[],"total":6}}`; string(body) != want {
		t.Errorf("应为 %s\n实际 %s", want, body)
	}
}
