package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
)

// fakeUser 只实现人员管理用到的 4 个 RPC, 并记下收到的请求。
// ⚠️ 嵌入接口占位其余方法: 意外调到别的方法会 nil panic, ⛔ 不会静默通过。
type fakeUser struct {
	userv1connect.UserServiceClient
	users   []*userv1.User
	total   int64
	gotList *userv1.ListUsersRequest
	gotBan  *userv1.BanUserRequest
	gotPerm *userv1.GrantPermissionRequest
}

func (f *fakeUser) ListUsers(_ context.Context, r *connect.Request[userv1.ListUsersRequest]) (*connect.Response[userv1.ListUsersResponse], error) {
	f.gotList = r.Msg
	return connect.NewResponse(&userv1.ListUsersResponse{Page: &userv1.UserPage{Items: f.users, Total: f.total, Page: r.Msg.Page, PageSize: r.Msg.PageSize}}), nil
}
func (f *fakeUser) BanUser(_ context.Context, r *connect.Request[userv1.BanUserRequest]) (*connect.Response[userv1.BanUserResponse], error) {
	f.gotBan = r.Msg
	return connect.NewResponse(&userv1.BanUserResponse{}), nil
}
func (f *fakeUser) GrantPermission(_ context.Context, r *connect.Request[userv1.GrantPermissionRequest]) (*connect.Response[userv1.GrantPermissionResponse], error) {
	f.gotPerm = r.Msg
	return connect.NewResponse(&userv1.GrantPermissionResponse{}), nil
}

const uid = "00000000-0000-0000-0000-000000000007"

func users(n int) []*userv1.User {
	out := make([]*userv1.User, n)
	for i := range out {
		out[i] = &userv1.User{Id: uid, Username: "u", Status: "active"}
	}
	return out
}

func list(t *testing.T, f *fakeUser, p api.ListAdminUsersParams) api.AdminUserPage {
	t.Helper()
	resp, err := NewHandler(f, nil).ListAdminUsers(context.Background(), api.ListAdminUsersRequestObject{Params: p})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	return api.AdminUserPage(resp.(api.ListAdminUsers200JSONResponse))
}

// ⭐ 下一页按 total 判断: 恰好整页 (20 条、total=20) 时 ⛔ 不给游标 ——
// 按"本页拿满"判会多给一个指向空页的游标, 客户端多打一次空请求。
func TestList_恰好整页时不给下一页游标(t *testing.T) {
	if got := list(t, &fakeUser{users: users(20), total: 20}, api.ListAdminUsersParams{}); got.NextCursor != nil {
		t.Fatalf("total=20 已全部返回, 不该有下一页游标")
	}
	// 阳性对照: 还有剩余时必须给, 且第二页从 offset 20 开始 (下游 page=2)
	f := &fakeUser{users: users(20), total: 21}
	got := list(t, f, api.ListAdminUsersParams{})
	if got.NextCursor == nil {
		t.Fatalf("total=21 只给了 20 条, 必须有下一页游标")
	}
	list(t, f, api.ListAdminUsersParams{Cursor: got.NextCursor})
	if f.gotList.Page != 2 || f.gotList.PageSize != 20 {
		t.Fatalf("第二页应是 page=2 size=20, 实际 page=%d size=%d", f.gotList.Page, f.gotList.PageSize)
	}
}

func TestList_status过滤原样下传(t *testing.T) {
	f := &fakeUser{}
	st := api.UserStatusBanned
	list(t, f, api.ListAdminUsersParams{Status: &st})
	if f.gotList.StatusFilter != "banned" {
		t.Fatalf("status 过滤应下传 banned, 实际 %q", f.gotList.StatusFilter)
	}
	list(t, f, api.ListAdminUsersParams{})
	if f.gotList.StatusFilter != "" {
		t.Fatalf("不传 status 应是全部 (空串), 实际 %q", f.gotList.StatusFilter)
	}
}

// ⭐⭐ 零权限账号的 permissions 是 [] 而不是 null (契约 required; 普通账号全是零权限)。
func TestList_零权限是空数组且authType空值当作password(t *testing.T) {
	got := list(t, &fakeUser{users: []*userv1.User{{Id: uid, Username: "newbie", Status: "active"}}, total: 1}, api.ListAdminUsersParams{})
	b, _ := json.Marshal(got)
	s := string(b)
	if !strings.Contains(s, `"permissions":[]`) || !strings.Contains(s, `"authType":"password"`) {
		t.Fatalf("零权限应为 []、authType 缺省 password, 实际: %s", s)
	}
	// 阳性对照: federated 与已有权限照原样带出
	got = list(t, &fakeUser{users: []*userv1.User{{Id: uid, AuthType: "federated", Permissions: []string{"content:adult"}}}, total: 1}, api.ListAdminUsersParams{})
	if got.Items[0].AuthType != api.AuthTypeFederated || got.Items[0].Permissions[0] != "content:adult" {
		t.Fatalf("federated / 权限应原样带出, 实际 %+v", got.Items[0])
	}
}

func TestWrite_目标用户与取值原样下传(t *testing.T) {
	f := &fakeUser{}
	h := NewHandler(f, nil)
	id := uuid.MustParse(uid)
	if _, err := h.UpdateUserStatus(context.Background(), api.UpdateUserStatusRequestObject{UserId: id, Body: &api.UpdateUserStatusJSONRequestBody{Status: api.UserStatusBanned}}); err != nil {
		t.Fatal(err)
	}
	if f.gotBan.TargetUserId != uid || f.gotBan.Status != "banned" {
		t.Fatalf("封禁请求不对: %+v", f.gotBan)
	}
	if _, err := h.GrantUserPermission(context.Background(), api.GrantUserPermissionRequestObject{UserId: id, Permission: "content:adult"}); err != nil {
		t.Fatal(err)
	}
	if f.gotPerm.TargetUserId != uid || f.gotPerm.Permission != "content:adult" {
		t.Fatalf("授权请求不对: %+v", f.gotPerm)
	}
}
