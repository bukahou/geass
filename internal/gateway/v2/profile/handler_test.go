package profile

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
)

// fakeUser 只实现 GetInfo。
// ⚠️ 嵌入接口占位其余方法: 测试若意外调到别的方法会 nil panic, ⛔ 不会静默通过。
type fakeUser struct {
	userv1connect.UserServiceClient
	user *userv1.User
	err  error
}

func (f *fakeUser) GetInfo(context.Context, *connect.Request[userv1.GetInfoRequest]) (*connect.Response[userv1.GetInfoResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&userv1.GetInfoResponse{User: f.user}), nil
}

func profileJSON(t *testing.T, h *Handler) string {
	t.Helper()
	resp, err := h.GetMyProfile(context.Background(), api.GetMyProfileRequestObject{})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	return string(b)
}

// ⭐⭐ 零权限用户的 permissions 必须是 [] 而不是 null。
//
// protojson 会省略空的 repeated 字段 ⇒ Go 侧拿到 nil ⇒ JSON 里是 null。
// 契约里 permissions 是 required, null 会让 Swift / TS 的生成代码解码失败 ——
// 而新注册与 akasha 首登【全都】是零权限, 也就是说这条坏了, 每个新用户都登不进来。
func TestProfile_零权限用户的permissions是空数组而不是null(t *testing.T) {
	got := profileJSON(t, NewHandler(&fakeUser{user: &userv1.User{
		Id: "00000000-0000-0000-0000-000000000001", Username: "newbie", Permissions: nil,
	}}))
	if !strings.Contains(got, `"permissions":[]`) {
		t.Fatalf("零权限必须序列化成 []，实际: %s", got)
	}
	// 阳性对照: 有权限时照原样带出, 否则上一条可能是"permissions 恒为空"骗过的
	got = profileJSON(t, NewHandler(&fakeUser{user: &userv1.User{
		Id: "00000000-0000-0000-0000-000000000001", Username: "admin", Permissions: []string{"content:adult"},
	}}))
	if !strings.Contains(got, `"permissions":["content:adult"]`) {
		t.Fatalf("权限应原样带出，实际: %s", got)
	}
}

// ⚠️ 畸形 id 不该让整个响应失败 —— 这是展示用映射, 不做认证决策。
func TestProfile_畸形id给零值而不是报错(t *testing.T) {
	got := profileJSON(t, NewHandler(&fakeUser{user: &userv1.User{Id: "not-a-uuid", Username: "x"}}))
	if !strings.Contains(got, `"id":"00000000-0000-0000-0000-000000000000"`) || !strings.Contains(got, `"username":"x"`) {
		t.Fatalf("畸形 id 应给零 UUID 且其余字段照常，实际: %s", got)
	}
}

// ⭐ 下游错误【原样透出】—— 由网关统一的错误分层映射成 HTTP 状态码 (401/404/5xx)。
// ⛔ 不能吞掉变成 200 + 空用户: 回调页会以为登录成功却拿到一个没有名字的人。
func TestProfile_下游错误原样透出(t *testing.T) {
	want := connect.NewError(connect.CodeUnauthenticated, errors.New("未登录"))
	_, err := NewHandler(&fakeUser{err: want}).GetMyProfile(context.Background(), api.GetMyProfileRequestObject{})
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("期望 unauthenticated 原样透出，实际: %v", err)
	}
}
