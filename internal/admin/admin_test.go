package admin

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass-v3/gen/admin/v1"
)

// TestLookupMediaTableRejectsUnknown 是 SQL 注入防线的直接断言:
// 表名/列名只能来自白名单命中后的注册项, 任何未命中输入必须报错 ——
// 报错路径一旦改成"宽容处理", 用户输入就可能进 fmt.Sprintf 的 SQL。
func TestLookupMediaTableRejectsUnknown(t *testing.T) {
	for _, bad := range []string{
		"anime; DROP TABLE users--", "anime'", "ANIME", " anime", "albums", // 表名≠类型名
		"", "history", "users",
	} {
		if _, err := lookupMediaTable(bad); err == nil {
			t.Errorf("lookupMediaTable(%q) 应拒绝, 却通过了", bad)
		}
	}
	// 正向: 8 个注册类型全部可查
	for _, mt := range mediaTables {
		if _, err := lookupMediaTable(mt.Type); err != nil {
			t.Errorf("注册类型 %q 反而查不到: %v", mt.Type, err)
		}
	}
}

// TestRegistryMatchesHistoryEnum 守住 registry 与 history.media_type 枚举的对齐。
//
// 这是最阴的一类漂移: enum 是 'album' (单数) 而表叫 'albums' —— 若有人"顺手统一"
// 把 Type 改成 albums, 所有 JOIN history 的查询会静默返回 0 行, 不报任何错。
func TestRegistryMatchesHistoryEnum(t *testing.T) {
	// 2026-08-30 从 information_schema 实取的 enum 定义
	enum := map[string]bool{"anime": true, "av": true, "ura_anime": true, "threed": true,
		"clip": true, "album": true, "drama": true, "movie": true}
	for _, mt := range mediaTables {
		if !enum[mt.Type] {
			t.Errorf("registry 类型 %q 不在 history.media_type 枚举里 —— JOIN history 会静默 0 行", mt.Type)
		}
	}
	if len(mediaTables) != len(enum) {
		t.Errorf("registry 有 %d 个类型, enum 有 %d 个 —— 有类型被漏掉", len(mediaTables), len(enum))
	}
}

// TestOrderExprsClosed 排序表达式必须是闭集 —— repository 直接把它拼进 SQL。
func TestOrderExprsClosed(t *testing.T) {
	for k, v := range orderExprs {
		if strings.ContainsAny(v, ";'\"") {
			t.Errorf("orderExprs[%q] 含可疑字符: %s", k, v)
		}
	}
	if _, err := (&Repository{}).ContentRanking(nil, "anime", "view; DROP--", 1); err == nil { //nolint:staticcheck
		t.Error("未知排序维度应报错")
	}
}

func TestClamp(t *testing.T) {
	cases := []struct{ v, def, max, want int }{
		{0, 10, 50, 10}, {-5, 10, 50, 10}, {30, 10, 50, 30}, {999, 10, 50, 50}, {50, 10, 50, 50},
	}
	for _, c := range cases {
		if got := clamp(c.v, c.def, c.max); got != c.want {
			t.Errorf("clamp(%d,%d,%d) = %d, 期望 %d", c.v, c.def, c.max, got, c.want)
		}
	}
}

// TestRequireAdmin 覆盖纵深防御: 无 header / 非数字 / 低权限 全拒, role>=3 放行。
func TestRequireAdmin(t *testing.T) {
	mk := func(role string) *connect.Request[adminv1.GetDashboardRequest] {
		req := connect.NewRequest(&adminv1.GetDashboardRequest{})
		if role != "" {
			req.Header().Set(MetadataKeyRole, role)
		}
		return req
	}
	for _, deny := range []string{"", "abc", "0", "1", "2", "-3"} {
		if err := requireAdmin(mk(deny)); err == nil {
			t.Errorf("role=%q 应被拒绝", deny)
		} else if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("role=%q 应返回 PermissionDenied, 实际 %v", deny, connect.CodeOf(err))
		}
	}
	for _, allow := range []string{"3", "4", "9"} {
		if err := requireAdmin(mk(allow)); err != nil {
			t.Errorf("role=%q 应放行, 实际 %v", allow, err)
		}
	}
}
