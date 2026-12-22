package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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

// fakeEdit 只实现改资料的五个 RPC, 并记下收到的请求。
type fakeEdit struct {
	adminv1connect.AdminServiceClient
	form    *adminv1.GetWorkFormResponse
	bulk    *adminv1.GetBulkFormResponse
	outcome *adminv1.SaveOutcome
	got     proto.Message
	gotUser string
	err     error
}

func (f *fakeEdit) ListWorkSelection(_ context.Context, r *connect.Request[adminv1.ListWorkSelectionRequest]) (*connect.Response[adminv1.ListWorkSelectionResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&adminv1.ListWorkSelectionResponse{Items: []*adminv1.WorkRef{{MediaType: "ura_anime", MediaId: 7}, {MediaType: "voice", MediaId: 8}}}), f.err
}
func (f *fakeEdit) GetWorkForm(_ context.Context, r *connect.Request[adminv1.GetWorkFormRequest]) (*connect.Response[adminv1.GetWorkFormResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(f.form), f.err
}
func (f *fakeEdit) SaveWork(_ context.Context, r *connect.Request[adminv1.SaveWorkRequest]) (*connect.Response[adminv1.SaveWorkResponse], error) {
	f.got, f.gotUser = r.Msg, r.Header().Get(identity.HeaderUserID)
	return connect.NewResponse(&adminv1.SaveWorkResponse{Outcome: f.outcome}), f.err
}
func (f *fakeEdit) GetBulkForm(_ context.Context, r *connect.Request[adminv1.GetBulkFormRequest]) (*connect.Response[adminv1.GetBulkFormResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(f.bulk), f.err
}
func (f *fakeEdit) SaveWorks(_ context.Context, r *connect.Request[adminv1.SaveWorksRequest]) (*connect.Response[adminv1.SaveWorksResponse], error) {
	f.got, f.gotUser = r.Msg, r.Header().Get(identity.HeaderUserID)
	return connect.NewResponse(&adminv1.SaveWorksResponse{Outcome: f.outcome}), f.err
}

const editUser = "01a0ffff-0000-7000-8000-00000000f001"

func editContext() context.Context {
	header := http.Header{}
	header.Set(identity.HeaderUserID, editUser)
	return client.WithForwardedMetadata(context.Background(), header)
}

func decode[T any](t *testing.T, body string) *T {
	t.Helper()
	var in T
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	return &in
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// 单部: 类型翻成下游的写法, 操作人透传网关注入的身份; 没写改成什么的直接 400 —— ⛔ 不能当成清空。
func TestSaveAdminWork_下传(t *testing.T) {
	save := func(f *fakeEdit, mt api.MediaType, body string) (api.SaveAdminWorkResponseObject, error) {
		return NewHandler(nil, f).SaveAdminWork(editContext(), api.SaveAdminWorkRequestObject{MediaType: mt, MediaId: 7, Body: decode[api.AdminWorkEdit](t, body)})
	}
	f := &fakeEdit{outcome: &adminv1.SaveOutcome{Changed: 1}}
	resp, err := save(f, api.MediaTypeUraanime, `{"changes":[{"key":"maker","from":"旧","to":"新"},{"key":"label","from":"旧","to":""}],"addTagIds":[1,2],"removeTagIds":[3],"actorId":"别人"}`)
	want := &adminv1.SaveWorkRequest{MediaType: "ura_anime", MediaId: 7, AddTagIds: []int64{1, 2}, RemoveTagIds: []int64{3},
		Changes: []*adminv1.FieldChange{{Key: "maker", From: "旧", To: "新"}, {Key: "label", From: "旧"}}}
	if err != nil || !proto.Equal(f.got, want) || f.gotUser != editUser {
		t.Errorf("下传 %v, 操作人 %q (%v)", f.got, f.gotUser, err)
	}
	if got := toJSON(t, resp); got != `{"changed":1,"unchanged":0}` {
		t.Errorf("响应 %s", got)
	}
	stale, _ := save(&fakeEdit{outcome: &adminv1.SaveOutcome{Changed: 1, StaleSeconds: 43200}}, api.MediaTypeAv, `{"changes":[]}`)
	if got := toJSON(t, stale); got != `{"changed":1,"staleSeconds":43200,"unchanged":0}` {
		t.Errorf("缓存没清掉时要带上多久: %s", got)
	}
	for name, tc := range map[string]struct {
		mt   api.MediaType
		body string
	}{
		"没写改成什么": {api.MediaTypeAv, `{"changes":[{"key":"maker","from":"旧"}]}`},
		"不认识的类型": {api.MediaType("game"), `{"changes":[]}`},
		"歌曲":     {api.MediaTypeSong, `{"changes":[]}`},
	} {
		f := &fakeEdit{}
		if _, err := save(f, tc.mt, tc.body); connect.CodeOf(err) != connect.CodeInvalidArgument || f.got != nil {
			t.Errorf("%s: 应直接 400, 实际 %v (下游收到 %v)", name, err, f.got)
		}
	}
}

// 被别人改过 → 409 带明细; 其余的错误 (撞名、写错、没有写权限、内部错误) 原样交回, 不能变成成功。
func TestSaveAdminWork_冲突(t *testing.T) {
	conflict := connect.NewError(connect.CodeAborted, errors.New("有 1 项刚被改过：国家"))
	detail, err := connect.NewErrorDetail(&adminv1.EditConflict{Items: []*adminv1.EditConflict_Item{{Key: "country", Label: "国家", Current: "JP", CurrentText: "日本"}}})
	if err != nil {
		t.Fatal(err)
	}
	conflict.AddDetail(detail)
	one := func(err error) (api.SaveAdminWorkResponseObject, error) {
		return NewHandler(nil, &fakeEdit{err: err}).SaveAdminWork(editContext(), api.SaveAdminWorkRequestObject{MediaType: api.MediaTypeMovie, MediaId: 1, Body: &api.AdminWorkEdit{}})
	}
	resp, err := one(conflict)
	const want = `{"code":"edit_conflict","conflicts":[{"current":"JP","currentText":"日本","key":"country","label":"国家"}],"message":"有 1 项刚被改过：国家"}`
	if _, ok := resp.(api.SaveAdminWork409JSONResponse); !ok || err != nil || toJSON(t, resp) != want {
		t.Errorf("应回 409 %s\n实际 %T %s (%v)", want, resp, toJSON(t, resp), err)
	}
	many := connect.NewError(connect.CodeAborted, errors.New("这期间有人改过"))
	bulk, err := NewHandler(nil, &fakeEdit{err: many}).SaveAdminWorks(editContext(), api.SaveAdminWorksRequestObject{Body: &api.AdminBulkEdit{MediaType: api.MediaTypeAv}})
	if _, ok := bulk.(api.SaveAdminWorks409JSONResponse); !ok || err != nil || toJSON(t, bulk) != `{"code":"edit_conflict","message":"这期间有人改过"}` {
		t.Errorf("批量应回 409: %T %s (%v)", bulk, toJSON(t, bulk), err)
	}
	for _, code := range []connect.Code{connect.CodeAlreadyExists, connect.CodeInvalidArgument, connect.CodeFailedPrecondition, connect.CodeNotFound, connect.CodeInternal} {
		denied := connect.NewError(code, errors.New("原因"))
		if resp, err := one(denied); !errors.Is(err, denied) || resp != nil {
			t.Errorf("%v 应原样交回, 实际 %v %v", code, resp, err)
		}
	}
}

func TestSaveAdminWorks_下传(t *testing.T) {
	save := func(f *fakeEdit, body string) (api.SaveAdminWorksResponseObject, error) {
		return NewHandler(nil, f).SaveAdminWorks(editContext(), api.SaveAdminWorksRequestObject{Body: decode[api.AdminBulkEdit](t, body)})
	}
	f := &fakeEdit{outcome: &adminv1.SaveOutcome{Changed: 2, Unchanged: 1}}
	resp, err := save(f, `{"mediaType":"uraanime","mediaIds":[3,1],"addTagIds":[5],"removeTagIds":[],"fill":{"key":"maker","value":"新","overwrite":true,"filled":4}}`)
	want := &adminv1.SaveWorksRequest{MediaType: "ura_anime", MediaIds: []int64{3, 1}, AddTagIds: []int64{5}, Fill: &adminv1.FillField{Key: "maker", Value: "新", Overwrite: true, Filled: 4}}
	if err != nil || !proto.Equal(f.got, want) || f.gotUser != editUser || toJSON(t, resp) != `{"changed":2,"unchanged":1}` {
		t.Errorf("下传 %v, 操作人 %q, 响应 %s (%v)", f.got, f.gotUser, toJSON(t, resp), err)
	}
	if _, err := save(f, `{"mediaType":"av","mediaIds":[1],"addTagIds":[5],"removeTagIds":[]}`); err != nil || f.got.(*adminv1.SaveWorksRequest).Fill != nil {
		t.Errorf("没有要填的字段就不带: %v (%v)", f.got, err)
	}
	for name, body := range map[string]string{
		"没写类型":     `{"mediaIds":[1],"addTagIds":[5]}`,
		"歌曲":       `{"mediaType":"song","mediaIds":[1],"addTagIds":[5]}`,
		"要盖掉却没说几部": `{"mediaType":"av","mediaIds":[1],"fill":{"key":"maker","value":"新","overwrite":true}}`,
	} {
		f := &fakeEdit{}
		if _, err := save(f, body); connect.CodeOf(err) != connect.CodeInvalidArgument || f.got != nil {
			t.Errorf("%s: 应直接 400, 实际 %v (下游收到 %v)", name, err, f.got)
		}
	}
}

func TestGetAdminWorkForm_响应(t *testing.T) {
	f := &fakeEdit{form: &adminv1.GetWorkFormResponse{
		Work: &adminv1.Work{MediaType: "ura_anime", MediaId: 7, Title: "真实标题"}, Taggable: true, TagIds: []int64{2}, Note: "不能改的",
		Tags: []*adminv1.EditTag{{Id: 2, Name: "甲", Works: 3, SelectedWorks: 1}, {Id: 3, Name: "没人用"}},
		Fields: []*adminv1.WorkFormField{
			{Field: &adminv1.EditField{Key: "title_jp", Label: "标题", Kind: adminv1.FieldKind_FIELD_KIND_TEXT, Required: true, MaxLength: 255, Wide: true}, Value: "真实标题"},
			{Field: &adminv1.EditField{Key: "volume", Label: "第几卷", Kind: adminv1.FieldKind_FIELD_KIND_NUMBER, MaxNumber: 9999}, Missing: true},
			{Field: &adminv1.EditField{Key: "kind", Label: "形式", Kind: adminv1.FieldKind_FIELD_KIND_OPTION, Options: []*adminv1.FieldOption{{Value: "a", Label: "甲"}}, Suggestions: []string{"x"}, Hint: "怎么填"}, Value: "a"},
		},
	}}
	get := func() (api.GetAdminWorkFormResponseObject, error) {
		return NewHandler(nil, f).GetAdminWorkForm(context.Background(), api.GetAdminWorkFormRequestObject{MediaType: api.MediaTypeUraanime, MediaId: 7})
	}
	resp, err := get()
	if err != nil || !proto.Equal(f.got, &adminv1.GetWorkFormRequest{MediaType: "ura_anime", MediaId: 7}) {
		t.Fatalf("下传 %v (%v)", f.got, err)
	}
	body := toJSON(t, resp)
	for _, want := range []string{
		`{"field":{"key":"title_jp","kind":"text","label":"标题","maxLength":255,"required":true,"wide":true},"missing":false,"value":"真实标题"}`,
		`{"field":{"key":"volume","kind":"number","label":"第几卷","maxNumber":9999,"required":false,"wide":false},"missing":true,"value":""}`,
		`{"field":{"hint":"怎么填","key":"kind","kind":"option","label":"形式","options":[{"label":"甲","value":"a"}],"required":false,"suggestions":["x"],"wide":false},"missing":false,"value":"a"}`,
		`"tagIds":[2]`, `"tags":[{"id":2,"name":"甲","selectedWorks":1,"works":3},{"id":3,"name":"没人用","selectedWorks":0,"works":0}]`, `"private":true`, `"note":"不能改的"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("响应里应有 %s\n实际 %s", want, body)
		}
	}
	f.form.Taggable, f.form.Tags, f.form.TagIds = false, nil, nil
	if resp, err := get(); err != nil || strings.Contains(toJSON(t, resp), `"tags"`) || !strings.Contains(toJSON(t, resp), `"tagIds":[]`) {
		t.Errorf("没有标签库时不给 tags: %s (%v)", toJSON(t, resp), err)
	}
	f.form.Fields[0].Field.Kind = 99
	if _, err := get(); err == nil {
		t.Error("不认识的形式应报错, 不能悄悄当成文字")
	}
}

func TestGetAdminBulkForm(t *testing.T) {
	f := &fakeEdit{bulk: &adminv1.GetBulkFormResponse{
		Count: 9, FillLimit: 200, Taggable: true, Samples: []*adminv1.Work{{MediaType: "voice", MediaId: 1, Title: "一"}},
		Fields: []*adminv1.BulkFormField{{Field: &adminv1.EditField{Key: "author", Label: "作者", Kind: adminv1.FieldKind_FIELD_KIND_NAMES, MaxLength: 100}, Filled: 4}},
	}}
	resp, err := NewHandler(nil, f).GetAdminBulkForm(context.Background(), api.GetAdminBulkFormRequestObject{Body: &api.AdminBulkFormRequest{MediaType: api.MediaTypeVoice, MediaIds: []int64{1, 2}}})
	if err != nil || !proto.Equal(f.got, &adminv1.GetBulkFormRequest{MediaType: "voice", MediaIds: []int64{1, 2}}) {
		t.Fatalf("下传 %v (%v)", f.got, err)
	}
	body := toJSON(t, resp)
	for _, want := range []string{`"count":9`, `"fillLimit":200`, `"private":true`, `"mediaType":"voice"`, `"tags":[]`, `"title":"一"`,
		`"fields":[{"field":{"key":"author","kind":"names","label":"作者","maxLength":100,"required":false,"wide":false},"filled":4}]`} {
		if !strings.Contains(body, want) {
			t.Errorf("响应里应有 %s\n实际 %s", want, body)
		}
	}
	f.got = nil
	if _, err := NewHandler(nil, f).GetAdminBulkForm(context.Background(), api.GetAdminBulkFormRequestObject{Body: &api.AdminBulkFormRequest{MediaIds: []int64{1}}}); connect.CodeOf(err) != connect.CodeInvalidArgument || f.got != nil {
		t.Errorf("没写类型应直接 400: %v", err)
	}
}

// 清单的条件与作品页翻成同一份, 认不出的取值同样 400。
func TestListAdminWorkSelection(t *testing.T) {
	f := &fakeEdit{}
	resp, err := NewHandler(nil, f).ListAdminWorkSelection(context.Background(), api.ListAdminWorkSelectionRequestObject{Params: api.ListAdminWorkSelectionParams{
		Type: ptr(api.MediaTypeUraanime), Missing: ptr(api.AdminWorkGapTags), Q: ptr("词"), Sort: ptr(api.AdminWorkSortViewers), Watched: ptr(false), Tag: ptr(int64(5)),
	}})
	if err != nil || toJSON(t, resp) != `{"items":[{"mediaId":7,"mediaType":"uraanime"},{"mediaId":8,"mediaType":"voice"}]}` {
		t.Fatalf("响应 %s (%v)", toJSON(t, resp), err)
	}
	list := &fakeWorks{}
	if _, err := listWorks(list, api.ListAdminWorksParams{Type: ptr(api.MediaTypeUraanime), Missing: ptr(api.AdminWorkGapTags), Q: ptr("词"), Sort: ptr(api.AdminWorkSortViewers), Watched: ptr(false), Tag: ptr(int64(5))}); err != nil {
		t.Fatal(err)
	}
	if got := f.got.(*adminv1.ListWorkSelectionRequest).GetFilter(); !proto.Equal(got, list.gotList) {
		t.Errorf("条件应与作品页相同\n清单 %v\n列表 %v", got, list.gotList)
	}
	f.got = nil
	if _, err := NewHandler(nil, f).ListAdminWorkSelection(context.Background(), api.ListAdminWorkSelectionRequestObject{Params: api.ListAdminWorkSelectionParams{Sort: ptr(api.AdminWorkSort("title"))}}); connect.CodeOf(err) != connect.CodeInvalidArgument || f.got != nil {
		t.Errorf("认不出的排序应 400: %v", err)
	}
}
