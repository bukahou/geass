package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/gen/admin/v1/adminv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
)

const (
	accountOne = "00000000-0000-0000-0000-000000000001"
	accountTwo = "00000000-0000-0000-0000-000000000002"
)

// protectedErr 下游说「这一项不能改」。
func protectedErr(reason userv1.ProtectionReason) error {
	e := connect.NewError(connect.CodeFailedPrecondition, errors.New("不能改的原因"))
	d, _ := connect.NewErrorDetail(&userv1.AccountProtected{Reason: reason})
	e.AddDetail(d)
	return e
}

// fakeAccounts 记下请求, 按 reason 拒绝或给固定的数据。
type fakeAccounts struct {
	userv1connect.UserServiceClient
	reason  userv1.ProtectionReason
	list    *userv1.ListAccountsRequest
	logins  *userv1.ListLoginAttemptsRequest
	release *userv1.ReleaseLockoutRequest
	locked  *userv1.ListLockoutsResponse
	mail    *userv1.GetMailReportResponse
	created *userv1.CreateAccountRequest
	issued  *userv1.IssueSetupCodeRequest
	code    *userv1.SetupCode
}

func (f *fakeAccounts) GetMailReport(context.Context, *connect.Request[userv1.GetMailReportRequest]) (*connect.Response[userv1.GetMailReportResponse], error) {
	return connect.NewResponse(f.mail), nil
}

func (f *fakeAccounts) refuse() error {
	if f.reason != 0 {
		return protectedErr(f.reason)
	}
	return nil
}

func (f *fakeAccounts) GrantPermission(context.Context, *connect.Request[userv1.GrantPermissionRequest]) (*connect.Response[userv1.GrantPermissionResponse], error) {
	return connect.NewResponse(&userv1.GrantPermissionResponse{}), f.refuse()
}
func (f *fakeAccounts) RevokePermission(context.Context, *connect.Request[userv1.RevokePermissionRequest]) (*connect.Response[userv1.RevokePermissionResponse], error) {
	return connect.NewResponse(&userv1.RevokePermissionResponse{}), f.refuse()
}
func (f *fakeAccounts) BanUser(context.Context, *connect.Request[userv1.BanUserRequest]) (*connect.Response[userv1.BanUserResponse], error) {
	return connect.NewResponse(&userv1.BanUserResponse{}), f.refuse()
}
func (f *fakeAccounts) RevokeAccountDevices(context.Context, *connect.Request[userv1.RevokeAccountDevicesRequest]) (*connect.Response[userv1.RevokeAccountDevicesResponse], error) {
	return connect.NewResponse(&userv1.RevokeAccountDevicesResponse{Revoked: 2, AccessMinutes: 15}), f.refuse()
}

func (f *fakeAccounts) CreateAccount(_ context.Context, r *connect.Request[userv1.CreateAccountRequest]) (*connect.Response[userv1.CreateAccountResponse], error) {
	f.created = r.Msg
	return connect.NewResponse(&userv1.CreateAccountResponse{Account: &userv1.AccountBrief{Id: accountTwo, Username: "two", Name: "乙"}, SetupCode: f.code}), nil
}
func (f *fakeAccounts) IssueSetupCode(_ context.Context, r *connect.Request[userv1.IssueSetupCodeRequest]) (*connect.Response[userv1.IssueSetupCodeResponse], error) {
	f.issued = r.Msg
	out := &userv1.IssueSetupCodeResponse{SetupCode: f.code}
	if r.Msg.GetSuspectedCompromise() {
		out.Revoked = &userv1.RevokeAccountDevicesResponse{Revoked: 2, AtOnce: true, AccessMinutes: 15}
	}
	return connect.NewResponse(out), f.refuse()
}

func (f *fakeAccounts) ListAccounts(_ context.Context, r *connect.Request[userv1.ListAccountsRequest]) (*connect.Response[userv1.ListAccountsResponse], error) {
	f.list = r.Msg
	return connect.NewResponse(&userv1.ListAccountsResponse{Total: 2, PageCount: 1, Accounts: []*userv1.Account{
		{Profile: &userv1.AccountBrief{Id: accountOne, Name: "甲"}, Permissions: []string{"*"}, Status: "active", PasswordSet: true, SetupCodeNote: "不能重置的原因", ProviderName: "Google"},
		{Profile: &userv1.AccountBrief{Id: accountTwo, Name: "乙"}, Status: "banned", CanIssueSetupCode: true},
	}}), nil
}

func (f *fakeAccounts) FindAccount(_ context.Context, r *connect.Request[userv1.FindAccountRequest]) (*connect.Response[userv1.FindAccountResponse], error) {
	out := &userv1.FindAccountResponse{}
	if r.Msg.GetName() == "甲" {
		out.UserId = accountOne
	}
	return connect.NewResponse(out), nil
}

func (f *fakeAccounts) ListLoginAttempts(_ context.Context, r *connect.Request[userv1.ListLoginAttemptsRequest]) (*connect.Response[userv1.ListLoginAttemptsResponse], error) {
	f.logins = r.Msg
	return connect.NewResponse(&userv1.ListLoginAttemptsResponse{Attempts: []*userv1.LoginAttempt{{Id: 1, Reason: "密码错误"}}, RetentionDays: 180}), nil
}

func (f *fakeAccounts) ListLockouts(context.Context, *connect.Request[userv1.ListLockoutsRequest]) (*connect.Response[userv1.ListLockoutsResponse], error) {
	return connect.NewResponse(f.locked), nil
}

func (f *fakeAccounts) ReleaseLockout(_ context.Context, r *connect.Request[userv1.ReleaseLockoutRequest]) (*connect.Response[userv1.ReleaseLockoutResponse], error) {
	f.release = r.Msg
	return connect.NewResponse(&userv1.ReleaseLockoutResponse{Released: true}), nil
}

// fakeConsole 运维与观看的下游。
type fakeConsole struct {
	adminv1connect.AdminServiceClient
	purged     []string
	operations *adminv1.ListOperationsRequest
	subjects   []*adminv1.OperationSubject
	cache      *adminv1.GetCacheReportResponse
	watchedIDs []string
}

func (f *fakeConsole) ListAccountWatching(_ context.Context, r *connect.Request[adminv1.ListAccountWatchingRequest]) (*connect.Response[adminv1.ListAccountWatchingResponse], error) {
	f.watchedIDs = r.Msg.GetUserIds()
	return connect.NewResponse(&adminv1.ListAccountWatchingResponse{RecentViewers: 1, RecentDays: 30, Accounts: []*adminv1.AccountWatching{{UserId: accountTwo, Seconds: 77}}}), nil
}

func (f *fakeConsole) PurgeMediaCache(_ context.Context, r *connect.Request[adminv1.PurgeMediaCacheRequest]) (*connect.Response[adminv1.PurgeMediaCacheResponse], error) {
	f.purged = append(f.purged, r.Msg.GetResource())
	return connect.NewResponse(&adminv1.PurgeMediaCacheResponse{DeletedKeys: 3}), nil
}

func (f *fakeConsole) GetCacheReport(context.Context, *connect.Request[adminv1.GetCacheReportRequest]) (*connect.Response[adminv1.GetCacheReportResponse], error) {
	return connect.NewResponse(f.cache), nil
}

func (f *fakeConsole) ListOperations(_ context.Context, r *connect.Request[adminv1.ListOperationsRequest]) (*connect.Response[adminv1.ListOperationsResponse], error) {
	f.operations = r.Msg
	return connect.NewResponse(&adminv1.ListOperationsResponse{Total: 1, PageCount: 1, Operations: []*adminv1.Operation{{Id: accountOne, Lead: "改了", Subjects: f.subjects}}}), nil
}

func TestProtected_原因翻成错误码(t *testing.T) {
	ctx, id := context.Background(), uuid.MustParse(accountOne)
	for reason, code := range map[userv1.ProtectionReason]string{
		userv1.ProtectionReason_PROTECTION_REASON_SELF:     "account_protected_self",
		userv1.ProtectionReason_PROTECTION_REASON_WILDCARD: "account_protected_wildcard",
		userv1.ProtectionReason_PROTECTION_REASON_MANAGER:  "account_protected_manager",
	} {
		h := NewHandler(&fakeAccounts{reason: reason}, nil)
		grant, err := h.GrantUserPermission(ctx, api.GrantUserPermissionRequestObject{UserId: id, Permission: "x"})
		if got, ok := grant.(api.GrantUserPermissiondefaultJSONResponse); err != nil || !ok || got.StatusCode != 412 || got.Body.Code != code || got.Body.Message != "不能改的原因" {
			t.Errorf("授权: %+v %v", grant, err)
		}
		revoke, err := h.RevokeUserPermission(ctx, api.RevokeUserPermissionRequestObject{UserId: id, Permission: "x"})
		if got, ok := revoke.(api.RevokeUserPermissiondefaultJSONResponse); err != nil || !ok || got.Body.Code != code {
			t.Errorf("撤权: %+v %v", revoke, err)
		}
		ban, err := h.UpdateUserStatus(ctx, api.UpdateUserStatusRequestObject{UserId: id, Body: &api.UpdateUserStatusJSONRequestBody{Status: "banned"}})
		if got, ok := ban.(api.UpdateUserStatusdefaultJSONResponse); err != nil || !ok || got.Body.Code != code {
			t.Errorf("封禁: %+v %v", ban, err)
		}
		setup, err := h.IssueAdminSetupCode(ctx, api.IssueAdminSetupCodeRequestObject{UserId: id, Body: &api.IssueAdminSetupCodeJSONRequestBody{}})
		if got, ok := setup.(api.IssueAdminSetupCodedefaultJSONResponse); err != nil || !ok || got.StatusCode != 412 || got.Body.Code != code {
			t.Errorf("发设定码: %+v %v", setup, err)
		}
		all, err := h.RevokeAdminAccountSessions(ctx, api.RevokeAdminAccountSessionsRequestObject{UserId: id})
		if got, ok := all.(api.RevokeAdminAccountSessionsdefaultJSONResponse); err != nil || !ok || got.Body.Code != code {
			t.Errorf("全部退出: %+v %v", all, err)
		}
	}
	if e := toProtected(connect.NewError(connect.CodeFailedPrecondition, errors.New("别的"))); e != nil {
		t.Errorf("没带原因的不能当成不能改: %+v", e)
	}
}

func TestListAdminAccounts(t *testing.T) {
	ctx, users, console := context.Background(), &fakeAccounts{}, &fakeConsole{}
	h := NewHandler(users, console)
	resp, err := h.ListAdminAccounts(ctx, api.ListAdminAccountsRequestObject{Params: api.ListAdminAccountsParams{Filter: ptr(api.AdminAccountFilterBlocked), Page: ptr(int32(2))}})
	if err != nil {
		t.Fatal(err)
	}
	page := resp.(api.ListAdminAccounts200JSONResponse)
	if users.list.GetFilter() != userv1.AccountFilter_ACCOUNT_FILTER_BLOCKED || users.list.GetPage() != 2 || strings.Join(console.watchedIDs, ",") != accountOne+","+accountTwo {
		t.Errorf("条件没有下传: %v %v", users.list, console.watchedIDs)
	}
	if page.Items[0].WatchedSeconds != 0 || page.Items[1].WatchedSeconds != 77 || page.RecentViewers != 1 || page.Items[0].Permissions[0] != (api.AdminHeldPermission{Key: "*", Label: "全部权限"}) || page.Items[1].Permissions == nil {
		t.Errorf("合起来的不对: %+v", page)
	}
	if a, b := page.Items[0], page.Items[1]; !a.PasswordSet || a.CanIssueSetupCode || a.SetupCodeNote == nil || *a.SetupCodeNote != "不能重置的原因" || b.PasswordSet || !b.CanIssueSetupCode || b.SetupCodeNote != nil || a.ProviderName == nil || *a.ProviderName != "Google" || b.ProviderName != nil {
		t.Errorf("能不能发设定码没有照下游说的给: %+v", page.Items)
	}
	for _, p := range []api.ListAdminAccountsParams{{Filter: ptr(api.AdminAccountFilter("x"))}, {Page: ptr(int32(0))}} {
		if _, err := h.ListAdminAccounts(ctx, api.ListAdminAccountsRequestObject{Params: p}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%+v 应 400, 实际 %v", p, err)
		}
	}
	for name, want := range map[string]bool{"甲": true, "没有这个人": false} {
		got, err := h.FindAdminAccount(ctx, api.FindAdminAccountRequestObject{Params: api.FindAdminAccountParams{Name: name}})
		if err != nil || (got.(api.FindAdminAccount200JSONResponse).UserId != nil) != want {
			t.Errorf("按名字找 %q: %+v %v", name, got, err)
		}
	}
}

// 建号与发设定码: 选项原样下传, 回答带 no-store; 下游没给码时建号照样成功 (没有码), 发码则算失败。
func TestSetupCode_回答(t *testing.T) {
	ctx, id := context.Background(), uuid.MustParse(accountTwo)
	users := &fakeAccounts{code: &userv1.SetupCode{Username: "two", Code: "ABCD", ExpiresAt: timestamppb.New(time.Unix(1_900_000_000, 0))}}
	h := NewHandler(users, nil)
	create := func() *httptest.ResponseRecorder {
		t.Helper()
		resp, err := h.CreateAdminAccount(ctx, api.CreateAdminAccountRequestObject{Body: &api.CreateAdminAccountJSONRequestBody{Username: "two", Email: ptr("two@example.test"), EmailVerified: true}})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		if err := resp.VisitCreateAdminAccountResponse(w); err != nil {
			t.Fatal(err)
		}
		return w
	}
	issue := func(suspected bool) (*httptest.ResponseRecorder, error) {
		resp, err := h.IssueAdminSetupCode(ctx, api.IssueAdminSetupCodeRequestObject{UserId: id, Body: &api.IssueAdminSetupCodeJSONRequestBody{SuspectedCompromise: suspected}})
		if err != nil {
			return nil, err
		}
		w := httptest.NewRecorder()
		return w, resp.VisitIssueAdminSetupCodeResponse(w)
	}

	w := create()
	if w.Code != 201 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"code":"ABCD"`) || !strings.Contains(w.Body.String(), `"username":"two"`) {
		t.Errorf("建号: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if users.created.GetEmail() != "two@example.test" || !users.created.GetEmailVerified() || users.created.GetName() != "" {
		t.Errorf("没有原样下传: %v", users.created)
	}
	for _, suspected := range []bool{false, true} {
		w, err := issue(suspected)
		if err != nil || w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), `"revoked"`) != suspected || users.issued.GetSuspectedCompromise() != suspected {
			t.Errorf("发码 (怀疑被盗 %v): %v %+v", suspected, err, w)
		}
	}
	users.code = nil
	if w := create(); w.Code != 201 || strings.Contains(w.Body.String(), "setupCode") {
		t.Errorf("没有码的建号: %d %s", w.Code, w.Body)
	}
	if _, err := issue(false); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("没有码却说发出去了: %v", err)
	}
}

func TestListAdminLogins(t *testing.T) {
	ctx, id := context.Background(), uuid.MustParse(accountTwo)
	users := &fakeAccounts{locked: &userv1.ListLockoutsResponse{UnknownNames: 3, Addresses: []*userv1.AddressLockout{{Ip: "203.0.113.9", Failures: 11}}}}
	h := NewHandler(users, nil)
	resp, err := h.ListAdminLogins(ctx, api.ListAdminLoginsRequestObject{Params: api.ListAdminLoginsParams{Result: ptr(api.AdminLoginResultFailed), User: &id, Page: ptr(int32(3))}})
	if err != nil {
		t.Fatal(err)
	}
	if users.logins.GetResult() != userv1.LoginResult_LOGIN_RESULT_FAILED || users.logins.GetUserId() != accountTwo || users.logins.GetPage() != 3 {
		t.Errorf("条件没有下传: %v", users.logins)
	}
	page := resp.(api.ListAdminLogins200JSONResponse)
	if page.Lockouts.UnknownNames != 3 || page.Lockouts.Addresses[0].Ip != "203.0.113.9" || page.Lockouts.Addresses[0].ReleasedAt != nil || page.Items[0].Account != nil || page.RetentionDays != 180 {
		t.Errorf("响应不对: %+v", page)
	}
	if raw, _ := json.Marshal(page); strings.Contains(string(raw), "null") {
		t.Errorf("空的列表不能是 null: %s", raw)
	}
	if _, err := h.ListAdminLogins(ctx, api.ListAdminLoginsRequestObject{Params: api.ListAdminLoginsParams{Result: ptr(api.AdminLoginResult("x"))}}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("不认识的结果应 400, 实际 %v", err)
	}
	if _, err := h.ReleaseAdminAddressLockout(ctx, api.ReleaseAdminAddressLockoutRequestObject{Ip: "203.0.113.9"}); err != nil || users.release.GetIp() != "203.0.113.9" {
		t.Errorf("解锁 IP 没有下传: %v %v", users.release, err)
	}
	if _, err := h.ReleaseAdminAccountLockout(ctx, api.ReleaseAdminAccountLockoutRequestObject{UserId: id}); err != nil || users.release.GetUserId() != accountTwo {
		t.Errorf("解锁账号没有下传: %v %v", users.release, err)
	}
}

func TestAdminCache(t *testing.T) {
	ctx := context.Background()
	console := &fakeConsole{cache: &adminv1.GetCacheReportResponse{
		State: adminv1.CacheState_CACHE_STATE_UNREACHABLE, Groups: []*adminv1.CacheGroup{{Resource: "ura_anime"}, {Resource: "tag"}}, UncachedTypes: []string{"album", "voice"},
	}}
	h := NewHandler(nil, console)
	resp, err := h.GetAdminCache(ctx, api.GetAdminCacheRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	got := resp.(api.GetAdminCache200JSONResponse)
	if got.State != api.AdminCacheStateUnreachable || got.Groups[0].Key != api.AdminCacheKeyUraanime || got.Groups[1].Key != api.AdminCacheKeyTag || got.Groups[0].Entries != nil || got.TotalEntries != nil || len(got.UncachedTypes) != 2 {
		t.Errorf("响应不对: %+v", got)
	}
	for _, key := range []api.AdminCacheKey{api.AdminCacheKeyUraanime, api.AdminCacheKeyTag} {
		if _, err := h.PurgeAdminCacheGroup(ctx, api.PurgeAdminCacheGroupRequestObject{CacheKey: key}); err != nil {
			t.Fatal(err)
		}
	}
	// ⛔ 认不出的、没有缓存的不能落成「清全部」
	for _, key := range []api.AdminCacheKey{"", "x", "album", "voice", "song"} {
		if _, err := h.PurgeAdminCacheGroup(ctx, api.PurgeAdminCacheGroupRequestObject{CacheKey: key}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%q 应 400, 实际 %v", key, err)
		}
	}
	if strings.Join(console.purged, ",") != "ura_anime,tag" {
		t.Errorf("下传的不对: %v", console.purged)
	}
	if _, err := h.PurgeAdminCache(ctx, api.PurgeAdminCacheRequestObject{}); err != nil || console.purged[2] != "" {
		t.Errorf("清全部: %v %v", console.purged, err)
	}
}

func TestListAdminOperations(t *testing.T) {
	console := &fakeConsole{subjects: []*adminv1.OperationSubject{
		{Kind: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_WORK, MediaType: "ura_anime", MediaId: 3, Name: "私密的标题"},
		{Kind: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_WORK, MediaType: "anime", MediaId: 4, Name: "公开的标题"},
		{Kind: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_WORK, MediaType: "以后的类型", MediaId: 5, Name: "不知道私不私密"},
		{Kind: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_ACCOUNT, UserId: accountOne, Name: "甲"},
		{Kind: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_CACHE},
		{Kind: adminv1.OperationSubjectKind_OPERATION_SUBJECT_KIND_CACHE, Name: "ura_anime"},
	}}
	resp, err := NewHandler(nil, console).ListAdminOperations(context.Background(), api.ListAdminOperationsRequestObject{Params: api.ListAdminOperationsParams{Kind: ptr(api.AdminOperationKindAccount)}})
	if err != nil {
		t.Fatal(err)
	}
	if console.operations.GetKind() != adminv1.OperationKind_OPERATION_KIND_ACCOUNT || console.operations.GetPage() != 1 {
		t.Errorf("条件没有下传: %v", console.operations)
	}
	s := resp.(api.ListAdminOperations200JSONResponse).Items[0].Subjects
	if !s[0].Private || *s[0].MediaType != api.MediaTypeUraanime || s[1].Private || !s[2].Private || s[2].Kind != api.AdminOperationSubjectKindOther {
		t.Errorf("私密标记不对: %+v", s[:3])
	}
	if s[3].UserId == nil || s[4].CacheKey != nil || *s[5].CacheKey != api.AdminCacheKeyUraanime {
		t.Errorf("对象不对: %+v", s[3:])
	}
}
