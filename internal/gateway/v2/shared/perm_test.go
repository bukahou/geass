package shared

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"connectrpc.com/connect"
)

// fakePermSource 记录调用次数, 用来证明"惰性 + 只查一次"。
type fakePermSource struct {
	calls  int
	perms  []string
	active bool
	err    error
}

func (f *fakePermSource) GetPermissions(context.Context, string) ([]string, bool, error) {
	f.calls++
	return f.perms, f.active, f.err
}

func hdr(kv ...string) http.Header {
	h := http.Header{}
	for i := 0; i+1 < len(kv); i += 2 {
		h.Set(kv[i], kv[i+1])
	}
	return h
}

// 网关已注入权限头时 (受限前缀), ⛔ 不得再查一次下游。
func Test权限_有头则不查下游(t *testing.T) {
	src := &fakePermSource{perms: []string{"content:adult"}, active: true}
	ctx := WithPermissions(context.Background(), hdr(
		"X-User-Id", "u1", "X-User-Permissions", "content:adult,user:manage"), src)

	if !HasPermission(ctx, PermContentAdult) {
		t.Fatal("头里有 content:adult, 应判为有权")
	}
	if src.calls != 0 {
		t.Fatalf("有头时不该调下游, 实际调了 %d 次", src.calls)
	}
}

// ⭐ 这条守的是本次改动的理由本身:
// library / search / by-facet 不在受限前缀上, 网关不注入权限头 ——
// 若只读头, 有权限的登录用户会被判成无权 (症状: 有权限却看不到私密空间)。
func Test权限_无头时自己查(t *testing.T) {
	src := &fakePermSource{perms: []string{"content:adult"}, active: true}
	ctx := WithPermissions(context.Background(), hdr("X-User-Id", "u1"), src)

	if !HasPermission(ctx, PermContentAdult) {
		t.Fatal("下游说有 content:adult, 应判为有权")
	}
	// 阳性对照: 把下游权限清空, 同一条路径必须翻转成"无权" ——
	// 否则上面那个 true 可能来自别处而不是这次查询。
	empty := &fakePermSource{perms: nil, active: true}
	ctx2 := WithPermissions(context.Background(), hdr("X-User-Id", "u1"), empty)
	if HasPermission(ctx2, PermContentAdult) {
		t.Fatal("下游无该权限, 应判为无权 (对照失败, 说明断言没在测这条路径)")
	}
}

func Test权限_一次请求只查一次(t *testing.T) {
	src := &fakePermSource{perms: []string{"content:adult"}, active: true}
	ctx := WithPermissions(context.Background(), hdr("X-User-Id", "u1"), src)
	for i := 0; i < 5; i++ {
		HasPermission(ctx, PermContentAdult)
	}
	if src.calls != 1 {
		t.Fatalf("同一请求内应只查一次, 实际 %d 次", src.calls)
	}
}

// 惰性: 不问权限的端点 (八个 related、季度目录) 不该付这次调用的成本。
func Test权限_不问就不查(t *testing.T) {
	src := &fakePermSource{perms: []string{"content:adult"}, active: true}
	_ = WithPermissions(context.Background(), hdr("X-User-Id", "u1"), src)
	if src.calls != 0 {
		t.Fatalf("未调用 HasPermission 不该触发查询, 实际 %d 次", src.calls)
	}
}

// fail-closed: 查不到 / 账号被封 一律当作无权。
func Test权限_失败与封禁都判无权(t *testing.T) {
	cases := map[string]*fakePermSource{
		"下游报错":  {perms: []string{"content:adult"}, active: true, err: errors.New("boom")},
		"账号不可用": {perms: []string{"content:adult"}, active: false},
	}
	for name, src := range cases {
		ctx := WithPermissions(context.Background(), hdr("X-User-Id", "u1"), src)
		if HasPermission(ctx, PermContentAdult) {
			t.Fatalf("%s: 应 fail-closed 判为无权", name)
		}
	}
}

func Test权限_匿名与通配(t *testing.T) {
	src := &fakePermSource{perms: []string{"content:adult"}, active: true}
	// 匿名 (无 X-User-Id): 无从查起, 判无权, 且不打下游。
	ctx := WithPermissions(context.Background(), hdr(), src)
	if HasPermission(ctx, PermContentAdult) {
		t.Fatal("匿名应判为无权")
	}
	if src.calls != 0 {
		t.Fatalf("匿名不该调下游, 实际 %d 次", src.calls)
	}
	// "*" 覆盖一切。
	star := WithPermissions(context.Background(), hdr("X-User-Permissions", "*"), nil)
	if !HasPermission(star, PermContentAdult) {
		t.Fatal("* 应覆盖一切权限")
	}
	// ⛔ 但不做部分通配。
	partial := WithPermissions(context.Background(), hdr("X-User-Permissions", "content:*"), nil)
	if HasPermission(partial, PermContentAdult) {
		t.Fatal("content:* 不应命中 content:adult (只支持精确匹配与单个 *)")
	}
}

// 无解析器的 ctx (直接从 background 来) 判无权 —— 忘了装中间件的失败方向必须是保守的。
func Test权限_未装配时判无权(t *testing.T) {
	if HasPermission(context.Background(), PermContentAdult) {
		t.Fatal("未装配解析器应判为无权")
	}
}

// ⭐ 查权限【没查成】与【没有权限】是两种答案: 前者 unavailable (重试就好), 后者 permission_denied。
// 两种都不放行。
func Test权限_没查成不答成没有权限(t *testing.T) {
	ctxOf := func(src *fakePermSource) context.Context {
		return WithPermissions(context.Background(), hdr("X-User-Id", "u1"), src)
	}
	down := &fakePermSource{err: errors.New("假故障")}
	for name, c := range map[string]struct {
		src  *fakePermSource
		want connect.Code
	}{
		"没查成":        {down, connect.CodeUnavailable},
		"查到了, 没有权限":  {&fakePermSource{active: true}, connect.CodePermissionDenied},
		"查到了, 账号不可用": {&fakePermSource{perms: []string{PermContentAdult}}, connect.CodePermissionDenied},
	} {
		if err := RequirePrivate(ctxOf(c.src), true); connect.CodeOf(err) != c.want {
			t.Errorf("%s: 应为 %v, 实际 %v", name, c.want, err)
		}
	}
	ctx := ctxOf(down)
	if HasPermission(ctx, PermContentAdult) {
		t.Error("没查成时不得当作有权限")
	}
	if err := RequirePrivate(ctx, false); err != nil {
		t.Errorf("公开内容不问权限, 实际 %v", err)
	}
	// v1 的收藏 / 历史按「看得见的类型」过滤: 没查成就报错, ⛔ 不悄悄只给公开的一部分
	if types, err := VisibleDownstreamTypes(ctx); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("没查成时不能给出一份看得见的类型, 实际 %v err=%v", types, err)
	}
}
