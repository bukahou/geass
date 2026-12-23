package admin

import (
	"context"
	"encoding/json"
	"errors"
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
)

// fakeWorks 只实现作品与标签四个 RPC, 并记下收到的请求。
type fakeWorks struct {
	adminv1connect.AdminServiceClient
	list    *adminv1.ListWorksResponse
	work    *adminv1.GetWorkResponse
	library *adminv1.GetTagLibraryResponse
	gotList *adminv1.ListWorksRequest
	gotWork *adminv1.GetWorkRequest
	gotTags *adminv1.GetTagLibraryRequest
	err     error
}

func (f *fakeWorks) GetConsoleShell(context.Context, *connect.Request[adminv1.GetConsoleShellRequest]) (*connect.Response[adminv1.GetConsoleShellResponse], error) {
	return connect.NewResponse(&adminv1.GetConsoleShellResponse{WorksTotal: 12, AccountsTotal: 5, QualityPending: 3, KeywordMaxLength: 100}), f.err
}

func (f *fakeWorks) ListWorks(_ context.Context, r *connect.Request[adminv1.ListWorksRequest]) (*connect.Response[adminv1.ListWorksResponse], error) {
	f.gotList = r.Msg
	return connect.NewResponse(f.list), f.err
}

func (f *fakeWorks) GetWork(_ context.Context, r *connect.Request[adminv1.GetWorkRequest]) (*connect.Response[adminv1.GetWorkResponse], error) {
	f.gotWork = r.Msg
	return connect.NewResponse(f.work), f.err
}

func (f *fakeWorks) GetTagLibrary(_ context.Context, r *connect.Request[adminv1.GetTagLibraryRequest]) (*connect.Response[adminv1.GetTagLibraryResponse], error) {
	f.gotTags = r.Msg
	return connect.NewResponse(f.library), f.err
}

func listWorks(f *fakeWorks, p api.ListAdminWorksParams) (api.AdminWorkPage, error) {
	if f.list == nil {
		f.list = &adminv1.ListWorksResponse{}
	}
	resp, err := NewHandler(nil, f).ListAdminWorks(context.Background(), api.ListAdminWorksRequestObject{Params: p})
	if err != nil {
		return api.AdminWorkPage{}, err
	}
	return api.AdminWorkPage(resp.(api.ListAdminWorks200JSONResponse)), nil
}

// 范围怎么定: 不给就看类型在哪一边, 类型也不给就是公开片库。公开与私密合起来正好是全部, 哪一边只看 shared.IsAdultType。
func TestListAdminWorks_范围(t *testing.T) {
	public, private := "anime,drama,movie,album", "av,ura_anime,threed,clip,voice"
	for _, tc := range []struct {
		name      string
		params    api.ListAdminWorksParams
		scope     api.AdminWorkScope
		types     string
		mediaType string
	}{
		{"都不给", api.ListAdminWorksParams{}, api.AdminWorkScopePublic, public, ""},
		{"只给公开的类型", api.ListAdminWorksParams{Type: ptr(api.MediaTypeAlbum)}, api.AdminWorkScopePublic, public, "album"},
		{"只给私密的类型", api.ListAdminWorksParams{Type: ptr(api.MediaTypeUraanime)}, api.AdminWorkScopePrivate, private, "ura_anime"},
		{"私密空间", api.ListAdminWorksParams{Scope: ptr(api.AdminWorkScopePrivate)}, api.AdminWorkScopePrivate, private, ""},
		{"全部里的一类", api.ListAdminWorksParams{Scope: ptr(api.AdminWorkScopeAll), Type: ptr(api.MediaTypeAnime)}, api.AdminWorkScopeAll, public + "," + private, "anime"},
	} {
		f := &fakeWorks{}
		got, err := listWorks(f, tc.params)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.Scope != tc.scope || f.gotList.GetMediaType() != tc.mediaType || !sameSet(f.gotList.GetScopeTypes(), strings.Split(tc.types, ",")) {
			t.Errorf("%s: 范围 %s, 下传 %v / %q", tc.name, got.Scope, f.gotList.GetScopeTypes(), f.gotList.GetMediaType())
		}
	}
}

func sameSet(got, want []string) bool {
	m := map[string]int{}
	for _, s := range got {
		m[s]++
	}
	for _, s := range want {
		m[s]--
	}
	for _, n := range m {
		if n != 0 {
			return false
		}
	}
	return true
}

// 每个条件原样翻给下游; 不给的不带; 排序与页码的默认值写在响应里, 客户端不用另猜。
func TestListAdminWorks_条件下传(t *testing.T) {
	f := &fakeWorks{list: &adminv1.ListWorksResponse{PageSize: 20, PageCount: 3, Total: 41}}
	got, err := listWorks(f, api.ListAdminWorksParams{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Sort != api.AdminWorkSortAddedAt || got.Page != 1 || got.PageCount != 3 || got.PageSize != 20 || got.Total != 41 {
		t.Errorf("默认值不对: %+v", got)
	}
	if in := f.gotList; in.GetMissing() != 0 || in.GetMissingAny() || in.Watched != nil || in.GetTagId() != 0 || in.GetKeyword() != "" || in.GetPage() != 1 {
		t.Errorf("没给的条件不该下传: %v", in)
	}
	for gap, want := range map[api.AdminWorkGap]adminv1.MetadataField{
		api.AdminWorkGapTags: adminv1.MetadataField_METADATA_FIELD_TAGS, api.AdminWorkGapDescription: adminv1.MetadataField_METADATA_FIELD_DESCRIPTION,
		api.AdminWorkGapReleaseDate: adminv1.MetadataField_METADATA_FIELD_RELEASE_DATE, api.AdminWorkGapCover: adminv1.MetadataField_METADATA_FIELD_COVER,
	} {
		if _, err := listWorks(f, api.ListAdminWorksParams{Missing: &gap}); err != nil || f.gotList.GetMissing() != want || f.gotList.GetMissingAny() {
			t.Errorf("缺 %s: 下传 %v (%v)", gap, f.gotList, err)
		}
	}
	if _, err := listWorks(f, api.ListAdminWorksParams{Missing: ptr(api.AdminWorkGapAny)}); err != nil || !f.gotList.GetMissingAny() || f.gotList.GetMissing() != 0 {
		t.Errorf("资料不全: 下传 %v (%v)", f.gotList, err)
	}
	for sort, want := range map[api.AdminWorkSort]adminv1.WorkSort{
		api.AdminWorkSortAddedAt: adminv1.WorkSort_WORK_SORT_ADDED_AT, api.AdminWorkSortViewers: adminv1.WorkSort_WORK_SORT_VIEWERS,
		api.AdminWorkSortFavorites: adminv1.WorkSort_WORK_SORT_FAVORITES, api.AdminWorkSortWatchedSeconds: adminv1.WorkSort_WORK_SORT_WATCHED_SECONDS,
		api.AdminWorkSortLastWatchedAt: adminv1.WorkSort_WORK_SORT_LAST_WATCHED_AT,
	} {
		if got, err := listWorks(f, api.ListAdminWorksParams{Sort: &sort}); err != nil || f.gotList.GetSort() != want || got.Sort != sort {
			t.Errorf("排序 %s: 下传 %v, 响应 %s (%v)", sort, f.gotList.GetSort(), got.Sort, err)
		}
	}
	got, err = listWorks(f, api.ListAdminWorksParams{Watched: ptr(false), Tag: ptr(int64(7)), Type: ptr(api.MediaTypeVoice), Q: ptr("50% _ '"), Page: ptr(int32(9))})
	if in := f.gotList; err != nil || in.Watched == nil || *in.Watched || in.GetTagId() != 7 || in.GetKeyword() != "50% _ '" || in.GetPage() != 9 || got.Page != 9 {
		t.Errorf("下传 %v (%v)", f.gotList, err)
	}
}

// 认不出的取值都是 400, 不悄悄当成没给; 下游给的错误码原样带出。
func TestListAdminWorks_认不出的取值(t *testing.T) {
	for name, p := range map[string]api.ListAdminWorksParams{
		"范围":       {Scope: ptr(api.AdminWorkScope("everything"))},
		"空的范围":     {Scope: ptr(api.AdminWorkScope(""))},
		"类型":       {Type: ptr(api.MediaType("ura_anime"))},
		"没有作品页的类型": {Type: ptr(api.MediaTypeSong)},
		"类型不在范围里":  {Scope: ptr(api.AdminWorkScopePublic), Type: ptr(api.MediaTypeAv)},
		"资料":       {Missing: ptr(api.AdminWorkGap("title"))},
		"排序":       {Sort: ptr(api.AdminWorkSort("title"))},
		"页码 0":     {Page: ptr(int32(0))},
		"页码 -3":    {Page: ptr(int32(-3))},
		"标签 0":     {Tag: ptr(int64(0)), Type: ptr(api.MediaTypeAnime)},
		"不是文字的搜索词": {Q: ptr("\xff\xfe")},
	} {
		f := &fakeWorks{}
		if _, err := listWorks(f, p); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应回 InvalidArgument, 实际 %v", name, err)
		}
		if f.gotList != nil {
			t.Errorf("%s: 不该再问下游, 实际 %v", name, f.gotList)
		}
	}
	f := &fakeWorks{err: connect.NewError(connect.CodeInvalidArgument, errors.New("搜索词太长"))}
	if _, err := listWorks(f, api.ListAdminWorksParams{}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("下游的错误码应原样带出, 实际 %v", err)
	}
}

// 一行作品: 类型翻成契约的写法、私密带标记、音乐没有观看人数、没有的时刻不给; 类型的顺序与主站导航一致。
func TestListAdminWorks_响应(t *testing.T) {
	at := time.Date(2031, 3, 10, 2, 0, 0, 0, time.UTC)
	got, err := listWorks(&fakeWorks{list: &adminv1.ListWorksResponse{
		GeneratedAt: timestamppb.New(at), PageCount: 1, PageSize: 20, Total: 2,
		Works: []*adminv1.Work{
			{MediaType: "ura_anime", MediaId: 5, Title: "真实标题", Subtitle: "社 · 2020", CoverUrl: "https://cdn.example.invalid/5.jpg", Viewers: proto.Int64(0), Favorites: 1, WatchedSeconds: 9,
				Missing: []adminv1.MetadataField{adminv1.MetadataField_METADATA_FIELD_TAGS, adminv1.MetadataField_METADATA_FIELD_COVER}, LastWatchedAt: timestamppb.New(at), AddedAt: timestamppb.New(at)},
			{MediaType: "album", MediaId: 6, Title: "专辑"},
		},
		TypeCounts:      []*adminv1.TypeCount{{MediaType: "voice", Count: 1}, {MediaType: "album", Count: 3}, {MediaType: "anime", Count: 0}},
		Tag:             &adminv1.Tag{Id: 3, Name: "签"},
		UnrecordedTypes: []string{"album"},
	}}, api.ListAdminWorksParams{Scope: ptr(api.AdminWorkScopeAll)})
	if err != nil {
		t.Fatal(err)
	}
	zero := int64(0)
	want := api.AdminWorkPage{
		GeneratedAt: at, Scope: api.AdminWorkScopeAll, Sort: api.AdminWorkSortAddedAt, Total: 2, Page: 1, PageSize: 20, PageCount: 1, ScopeTotal: 4,
		TypeCounts:      []api.AdminTypeCount{{MediaType: api.MediaTypeAnime}, {MediaType: api.MediaTypeAlbum, Count: 3}, {MediaType: api.MediaTypeVoice, Count: 1}},
		Tag:             &api.AdminTag{Id: 3, Name: "签"},
		UnrecordedTypes: []api.MediaType{api.MediaTypeAlbum},
		Items: []api.AdminWork{
			{MediaType: api.MediaTypeUraanime, MediaId: 5, Private: true, Title: "真实标题", Subtitle: "社 · 2020", CoverUrl: "https://cdn.example.invalid/5.jpg",
				Missing: []api.AdminMetadataField{api.AdminMetadataFieldTags, api.AdminMetadataFieldCover}, Viewers: &zero, Favorites: 1, WatchedSeconds: 9, LastWatchedAt: &at, AddedAt: &at},
			{MediaType: api.MediaTypeAlbum, MediaId: 6, Title: "专辑", Missing: []api.AdminMetadataField{}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("响应不符\n得到 %+v\n期望 %+v", got, want)
	}
}

func getWork(f *fakeWorks, mt api.MediaType, id int64) (api.AdminWorkDetail, error) {
	resp, err := NewHandler(nil, f).GetAdminWork(context.Background(), api.GetAdminWorkRequestObject{MediaType: mt, MediaId: id})
	if err != nil {
		return api.AdminWorkDetail{}, err
	}
	return api.AdminWorkDetail(resp.(api.GetAdminWork200JSONResponse)), nil
}

// 详情: 没有标签库与一个标签都没有是两回事; 没填的简介、没有的进度不给; 不在片库的 404 原样带出。
func TestGetAdminWork(t *testing.T) {
	at := time.Date(2031, 3, 10, 2, 0, 0, 0, time.UTC)
	f := &fakeWorks{work: &adminv1.GetWorkResponse{
		GeneratedAt: timestamppb.New(at), Work: &adminv1.Work{MediaType: "ura_anime", MediaId: 5, Title: "t"}, Description: "简介", Taggable: true,
		Tags: []*adminv1.Tag{{Id: 1, Name: "签"}}, Facts: []*adminv1.WorkFact{{Label: "制作", Value: "社"}}, LastProgressPercent: proto.Int32(0),
		RecentWatches: []*adminv1.WorkWatch{{UserName: "甲", Seconds: 60, Sessions: 2, LastStartedAt: timestamppb.New(at)}},
		Quality:       &adminv1.WorkQuality{Measured: true, Clarity: "480p", LowReason: adminv1.LowReason_LOW_REASON_SD, Mark: adminv1.QualityMark_QUALITY_MARK_ACCEPTED},
	}}
	got, err := getWork(f, api.MediaTypeUraanime, 5)
	if err != nil || f.gotWork.GetMediaType() != "ura_anime" || f.gotWork.GetMediaId() != 5 {
		t.Fatalf("下传 %v (%v)", f.gotWork, err)
	}
	if got.Description == nil || *got.Description != "简介" || got.Tags == nil || !reflect.DeepEqual(*got.Tags, []api.AdminTag{{Id: 1, Name: "签"}}) ||
		!reflect.DeepEqual(got.Facts, []api.AdminWorkFact{{Label: "制作", Value: "社"}}) || got.LastProgressPercent == nil || *got.LastProgressPercent != 0 ||
		!reflect.DeepEqual(got.RecentWatches, []api.AdminWorkWatch{{UserName: "甲", Seconds: 60, Sessions: 2, WatchedAt: at}}) || !got.Work.Private {
		t.Errorf("详情不符: %+v", got)
	}

	if q := got.Quality; q == nil || *q.LowReason != api.AdminLowReasonSd || q.Mark != api.AdminQualityMarkAccepted {
		t.Errorf("画质不符: %+v", got.Quality)
	}

	f.work = &adminv1.GetWorkResponse{Work: &adminv1.Work{MediaType: "anime"}, Taggable: true}
	if got, _ = getWork(f, api.MediaTypeAnime, 1); got.Tags == nil || len(*got.Tags) != 0 || got.Description != nil || got.LastProgressPercent != nil || got.Quality != nil {
		t.Errorf("一个标签都没有应给空数组, 没填的不给: %+v", got)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "null") {
		t.Errorf("不该有 null: %s", b)
	}
	f.work = &adminv1.GetWorkResponse{Work: &adminv1.Work{MediaType: "album"}}
	if got, _ = getWork(f, api.MediaTypeAlbum, 1); got.Tags != nil {
		t.Errorf("没有标签库的类型不给 tags: %+v", got.Tags)
	}

	f.gotWork = nil
	for _, mt := range []api.MediaType{"nope", api.MediaTypeSong} {
		if _, err := getWork(f, mt, 1); connect.CodeOf(err) != connect.CodeInvalidArgument || f.gotWork != nil {
			t.Errorf("类型 %q 应回 InvalidArgument 且不问下游, 实际 %v", mt, err)
		}
	}
	f.err = connect.NewError(connect.CodeNotFound, errors.New("片库里没有这部作品"))
	if _, err := getWork(f, api.MediaTypeAnime, 404); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("不在片库应回 NotFound, 实际 %v", err)
	}
}

// 标签页: 不给类型是动画; 类型按主站导航的顺序; 库里没有标签时是空数组。
func TestGetAdminTagLibrary(t *testing.T) {
	f := &fakeWorks{library: &adminv1.GetTagLibraryResponse{
		TaggableTypes: []string{"anime", "av", "movie"}, InUse: 1, Unwatched: 1,
		Tags: []*adminv1.TagUsage{{Id: 1, Name: "签", Works: 3, WatchedWorks: 2, WatchRecords: 5}, {Id: 2, Name: "没在用"}},
	}}
	get := func(mt *api.MediaType) (api.AdminTagLibrary, error) {
		resp, err := NewHandler(nil, f).GetAdminTagLibrary(context.Background(), api.GetAdminTagLibraryRequestObject{Params: api.GetAdminTagLibraryParams{Type: mt}})
		if err != nil {
			return api.AdminTagLibrary{}, err
		}
		return api.AdminTagLibrary(resp.(api.GetAdminTagLibrary200JSONResponse)), nil
	}
	got, err := get(nil)
	want := api.AdminTagLibrary{
		Type: api.MediaTypeAnime, Types: []api.MediaType{api.MediaTypeAnime, api.MediaTypeMovie, api.MediaTypeAv}, Total: 2, InUse: 1, Unwatched: 1,
		Items: []api.AdminTagUsage{{Id: 1, Name: "签", Works: 3, WatchedWorks: 2, WatchRecords: 5}, {Id: 2, Name: "没在用"}},
	}
	if err != nil || f.gotTags.GetMediaType() != "anime" || !reflect.DeepEqual(got, want) {
		t.Errorf("得到 %+v (%v), 下传 %v\n期望 %+v", got, err, f.gotTags, want)
	}
	if got, err = get(ptr(api.MediaTypeUraanime)); err != nil || !got.Private || f.gotTags.GetMediaType() != "ura_anime" {
		t.Errorf("里番: %+v (%v), 下传 %v", got, err, f.gotTags)
	}
	if _, err := get(ptr(api.MediaType("lifan"))); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("认不出的类型应回 InvalidArgument, 实际 %v", err)
	}
	f.library = &adminv1.GetTagLibraryResponse{}
	if got, _ = get(nil); got.Items == nil || got.Types == nil {
		t.Errorf("空的也要是数组: %+v", got)
	}
}

func TestGetAdminShell(t *testing.T) {
	resp, err := NewHandler(nil, &fakeWorks{}).GetAdminShell(context.Background(), api.GetAdminShellRequestObject{})
	if want := (api.GetAdminShell200JSONResponse{WorksTotal: 12, AccountsTotal: 5, QualityPending: 3, KeywordMaxLength: 100}); err != nil || resp != api.GetAdminShellResponseObject(want) {
		t.Errorf("得到 %+v (%v)", resp, err)
	}
}
