package admin

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fakeReport 只实现总览与观看两个 RPC, 并记下收到的请求。嵌入接口占位其余方法: 意外调到会 nil panic。
type fakeReport struct {
	adminv1connect.AdminServiceClient
	overview    *adminv1.GetOverviewResponse
	report      *adminv1.GetWatchReportResponse
	gotOverview *adminv1.GetOverviewRequest
	gotReport   *adminv1.GetWatchReportRequest
	err         error
}

func (f *fakeReport) GetOverview(_ context.Context, r *connect.Request[adminv1.GetOverviewRequest]) (*connect.Response[adminv1.GetOverviewResponse], error) {
	f.gotOverview = r.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(f.overview), nil
}

func (f *fakeReport) GetWatchReport(_ context.Context, r *connect.Request[adminv1.GetWatchReportRequest]) (*connect.Response[adminv1.GetWatchReportResponse], error) {
	f.gotReport = r.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(f.report), nil
}

func getOverview(t *testing.T, f *fakeReport) api.AdminOverview {
	t.Helper()
	resp, err := NewHandler(&fakeAccounts{locked: &userv1.ListLockoutsResponse{Accounts: make([]*userv1.AccountLockout, 2), Addresses: make([]*userv1.AddressLockout, 1)}}, f).GetAdminOverview(context.Background(), api.GetAdminOverviewRequestObject{})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	return api.AdminOverview(resp.(api.GetAdminOverview200JSONResponse))
}

func secs(mediaType string, n int64) *adminv1.TypeSeconds {
	return &adminv1.TypeSeconds{MediaType: mediaType, Seconds: n}
}

// 每一类下游类型恰好落进公开或私密一边, 归属只看 shared.IsAdultType; 认不出的类型算私密 (合计不能少)。
func TestOverview_每天按公开与私密合成两份(t *testing.T) {
	for _, tc := range []struct {
		mediaType string
		private   bool
	}{
		{"anime", false}, {"movie", false}, {"drama", false}, {"album", false},
		{"av", true}, {"ura_anime", true}, {"threed", true}, {"clip", true}, {"voice", true},
		{"没见过的类型", true},
	} {
		got := getOverview(t, &fakeReport{overview: &adminv1.GetOverviewResponse{
			Days: []*adminv1.WatchDay{{Date: "2031-03-10", ByType: []*adminv1.TypeSeconds{secs(tc.mediaType, 7)}}},
		}}).Watch.Days
		wantPublic, wantPrivate := int64(7), int64(0)
		if tc.private {
			wantPublic, wantPrivate = 0, 7
		}
		if len(got) != 1 || got[0].PublicSeconds != wantPublic || got[0].PrivateSeconds != wantPrivate {
			t.Errorf("%s: 期望公开 %d / 私密 %d, 实际 %+v", tc.mediaType, wantPublic, wantPrivate, got)
		}
	}
	mixed := getOverview(t, &fakeReport{overview: &adminv1.GetOverviewResponse{Days: []*adminv1.WatchDay{
		{Date: "2031-03-09"},
		{Date: "2031-03-10", ByType: []*adminv1.TypeSeconds{secs("anime", 1), secs("movie", 2), secs("av", 4), secs("voice", 8)}},
	}}}).Watch.Days
	if len(mixed) != 2 || mixed[0].PublicSeconds != 0 || mixed[1].PublicSeconds != 3 || mixed[1].PrivateSeconds != 12 {
		t.Errorf("没人看的日子要在, 同一天要累加: %+v", mixed)
	}
	if b, _ := json.Marshal(mixed[1]); !strings.Contains(string(b), `"date":"2031-03-10"`) {
		t.Errorf("日期应是 2031-03-10, 实际 %s", b)
	}
}

// 最近观看: 私密作品照常给标题与封面, 并带 private = true; 作品已不在片库时没有 title 字段。
// 总览上的「锁着的」来自 user 服务, 与登录失败次数放在一起。
func TestOverview_锁着的账号与IP(t *testing.T) {
	o := getOverview(t, &fakeReport{overview: &adminv1.GetOverviewResponse{FailedLogins: 4, FailedLoginWindowDays: 30}})
	if want := (api.AdminFailedLogins{WindowDays: 30, Count: 4, LockedAccounts: 2, LockedAddresses: 1}); o.FailedLogins != want {
		t.Errorf("得到 %+v", o.FailedLogins)
	}
}

func TestOverview_私密作品给真实标题并带标记(t *testing.T) {
	at := time.Date(2031, 3, 10, 2, 0, 0, 0, time.UTC)
	got := getOverview(t, &fakeReport{overview: &adminv1.GetOverviewResponse{RecentWatches: []*adminv1.WatchedWork{
		{MediaType: "ura_anime", MediaId: 5, Title: proto.String("真实标题"), CoverUrl: "https://cdn.example.invalid/5.jpg", UserName: "甲", Seconds: 60, LastStartedAt: timestamppb.New(at)},
		{MediaType: "anime", MediaId: 6, UserName: "甲", Seconds: 1, LastStartedAt: timestamppb.New(at)},
	}}}).RecentWatches
	title := "真实标题"
	want := []api.AdminWatchedWork{
		{MediaType: api.MediaTypeUraanime, MediaId: 5, Private: true, Title: &title, CoverUrl: "https://cdn.example.invalid/5.jpg", UserName: "甲", Seconds: 60, WatchedAt: at},
		{MediaType: api.MediaTypeAnime, MediaId: 6, Private: false, UserName: "甲", Seconds: 1, WatchedAt: at},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("最近观看不符\n得到 %+v\n期望 %+v", got, want)
	}
}

// 最近入库只列公开片库: 传给下游的类型里没有私密类型; 下游多给了也不放出去 (这一段没有私密标记, 客户端不会遮)。
func TestOverview_最近入库只有公开类型(t *testing.T) {
	f := &fakeReport{overview: &adminv1.GetOverviewResponse{RecentAdditions: []*adminv1.AddedWork{
		{MediaType: "av", MediaId: 1, Title: "私密"}, {MediaType: "album", MediaId: 2, Title: "公开"},
	}}}
	got := getOverview(t, f).RecentAdditions
	if len(got) != 1 || got[0].MediaType != api.MediaTypeAlbum {
		t.Errorf("只应剩公开的那一部, 实际 %+v", got)
	}
	types := f.gotOverview.GetRecentAdditionTypes()
	for _, mt := range types {
		if shared.IsAdultType(shared.ContractMediaType(mt)) {
			t.Errorf("传给下游的类型里有私密类型 %s", mt)
		}
	}
	for _, mt := range []string{"anime", "drama", "movie", "album"} {
		if !strings.Contains(strings.Join(types, ","), mt) {
			t.Errorf("传给下游的类型里漏了 %s: %v", mt, types)
		}
	}
}

// 片库表: 行序与主站导航一致、公开的在前; 比例由后端算; 音乐没有「看过」; 空的一类比例是 0 不是 NaN。
func TestOverview_片库表(t *testing.T) {
	got := getOverview(t, &fakeReport{overview: &adminv1.GetOverviewResponse{LibraryWindowDays: 60, Library: []*adminv1.LibraryType{
		{MediaType: "drama", Total: 0, Watched: proto.Int64(0)}, {MediaType: "voice", Total: 8, Watched: proto.Int64(2)},
		{MediaType: "movie", Total: 4, Watched: proto.Int64(1)}, {MediaType: "album", Total: 3}, {MediaType: "anime", Total: 1, Watched: proto.Int64(1)},
	}}}).LibraryTypes
	var order []api.MediaType
	ratio := map[api.MediaType]any{}
	for _, l := range got.Items {
		order = append(order, l.MediaType)
		if l.Private != shared.IsAdultType(l.MediaType) {
			t.Errorf("%s 的私密标记不对", l.MediaType)
		}
		if l.Watched == nil {
			ratio[l.MediaType] = nil
		} else {
			ratio[l.MediaType] = l.Watched.Ratio
		}
	}
	if want := []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeDrama, api.MediaTypeAlbum, api.MediaTypeVoice}; !reflect.DeepEqual(order, want) {
		t.Errorf("行序应为 %v, 实际 %v", want, order)
	}
	if want := map[api.MediaType]any{api.MediaTypeAnime: 1.0, api.MediaTypeMovie: 0.25, api.MediaTypeDrama: 0.0, api.MediaTypeAlbum: nil, api.MediaTypeVoice: 0.25}; !reflect.DeepEqual(ratio, want) {
		t.Errorf("比例应为 %v, 实际 %v", want, ratio)
	}
	if got.WindowDays != 60 {
		t.Errorf("统计天数应原样带出, 实际 %d", got.WindowDays)
	}
}

// 什么都没有时, 每个数组都是 [] 而不是 null (契约里都是 required)。
func TestReport_空结果没有null(t *testing.T) {
	f := &fakeReport{overview: &adminv1.GetOverviewResponse{}, report: &adminv1.GetWatchReportResponse{}}
	o, _ := json.Marshal(getOverview(t, f))
	resp, err := NewHandler(nil, f).GetAdminWatchReport(context.Background(), api.GetAdminWatchReportRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	w, _ := json.Marshal(resp)
	for name, body := range map[string]string{"总览": string(o), "观看": string(w)} {
		if strings.Contains(body, "null") || !strings.Contains(body, `"recentWatches":[]`) {
			t.Errorf("%s 不该有 null: %s", name, body)
		}
	}
}

// 观看页: 天数原样下传、不传就不带; 明写 0 是错的参数, 不能变成默认; 下游的错误码原样带出。看完程度的合计由后端给。
func TestWatchReport_天数与合计(t *testing.T) {
	f := &fakeReport{report: &adminv1.GetWatchReportResponse{Days: 60, DayOptions: []int32{30, 60}, Completion: []*adminv1.CompletionByType{
		{MediaType: "ura_anime", Completed: 1, AboveHalf: 2, BelowHalf: 3}, {MediaType: "anime", Completed: 10},
	}}}
	call := func(days *int32) (api.AdminWatchReport, error) {
		resp, err := NewHandler(nil, f).GetAdminWatchReport(context.Background(), api.GetAdminWatchReportRequestObject{Params: api.GetAdminWatchReportParams{Days: days}})
		if err != nil {
			return api.AdminWatchReport{}, err
		}
		return api.AdminWatchReport(resp.(api.GetAdminWatchReport200JSONResponse)), nil
	}
	got, err := call(ptr(int32(60)))
	if err != nil || f.gotReport.GetDays() != 60 {
		t.Fatalf("天数应原样下传 60, 实际 %d (%v)", f.gotReport.GetDays(), err)
	}
	if want := (api.AdminCompletion{Records: 16, Completed: 11, AboveHalf: 2, BelowHalf: 3}); got.Completion.Total != want {
		t.Errorf("合计应为 %+v, 实际 %+v", want, got.Completion.Total)
	}
	if len(got.Completion.ByType) != 2 || got.Completion.ByType[0].MediaType != api.MediaTypeUraanime || got.Completion.ByType[0].Completion.Records != 6 {
		t.Errorf("每类应带自己的三档与小计, 实际 %+v", got.Completion.ByType)
	}
	if !reflect.DeepEqual(got.DayOptions, []int32{30, 60}) {
		t.Errorf("可选天数应原样带出, 实际 %v", got.DayOptions)
	}
	if _, err := call(nil); err != nil || f.gotReport.GetDays() != 0 {
		t.Errorf("不传天数应由下游取默认, 实际下传 %d (%v)", f.gotReport.GetDays(), err)
	}
	if _, err := call(ptr(int32(0))); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("明写 days=0 应回 InvalidArgument, 实际 %v", err)
	}
	f.err = connect.NewError(connect.CodePermissionDenied, nil)
	if _, err := call(nil); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("下游拒绝应原样带出, 实际 %v", err)
	}
}

// 近几天有没寄出的信才说; 说的是最近那一封。发信那一块自己的接口原样给出。
func TestOverview_没寄出的信(t *testing.T) {
	at := timestamppb.New(time.Date(2031, 3, 10, 4, 5, 6, 0, time.UTC))
	latest, older := &userv1.UndeliveredLetter{At: at, Letter: "找回密码", Reason: "连不上"}, &userv1.UndeliveredLetter{At: at, Letter: "设定码", Reason: "超时"}
	overviewWith := func(mail *userv1.GetMailReportResponse) *api.AdminMailFailures {
		t.Helper()
		resp, err := NewHandler(&fakeAccounts{locked: &userv1.ListLockoutsResponse{}, mail: mail}, &fakeReport{overview: &adminv1.GetOverviewResponse{}}).
			GetAdminOverview(context.Background(), api.GetAdminOverviewRequestObject{})
		if err != nil {
			t.Fatal(err)
		}
		return resp.(api.GetAdminOverview200JSONResponse).MailFailures
	}
	if got := overviewWith(&userv1.GetMailReportResponse{Enabled: true, WindowDays: 7, Sent: 9}); got != nil {
		t.Errorf("都寄出了: %+v", got)
	}
	if got := overviewWith(&userv1.GetMailReportResponse{}); got != nil {
		t.Errorf("不发信: %+v", got)
	}
	mail := &userv1.GetMailReportResponse{Enabled: true, WindowDays: 7, Sent: 9, Failed: 12, RecentFailures: []*userv1.UndeliveredLetter{latest, older}}
	want := api.AdminUndeliveredLetter{At: at.AsTime(), Letter: "找回密码", Reason: "连不上"}
	if got := overviewWith(mail); got == nil || got.Count != 12 || got.WindowDays != 7 || got.Latest != want {
		t.Errorf("有没寄出的: %+v", got)
	}

	resp, err := NewHandler(&fakeAccounts{mail: mail}, nil).GetAdminMail(context.Background(), api.GetAdminMailRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.(api.GetAdminMail200JSONResponse); !got.Enabled || got.Sent != 9 || got.Failed != 12 || got.LastSentAt != nil || len(got.RecentFailures) != 2 || got.RecentFailures[0] != want {
		t.Errorf("发信那一块: %+v", got)
	}
}
