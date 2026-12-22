package admin

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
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
	// 正向: 注册类型全部可查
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
	// 从 information_schema 实取的 enum 定义 (与 internal/history/schema.sql 一致)
	enum := map[string]bool{"anime": true, "av": true, "ura_anime": true, "threed": true,
		"clip": true, "album": true, "drama": true, "movie": true, "voice": true}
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

// TestRequireAdmin 覆盖纵深防御。
//
// ⚠️ 2026-09-05 从 role 数字换成权限字符串。判据的形状变了但性质没变:
// 【缺失、无法识别、不够格】三类都必须拒绝, ⛔ 不得有任何一类被当成放行。
//
// 尤其 header 缺失那条: 把"没注入"当成"跳过检查"会让一个配错的 gateway
// 变成全站越权 —— 那正是纵深防御这一层存在的理由。
func TestRequireAdmin(t *testing.T) {
	mk := func(perms string) *connect.Request[adminv1.GetDashboardRequest] {
		req := connect.NewRequest(&adminv1.GetDashboardRequest{})
		if perms != "" {
			req.Header().Set(MetadataKeyPermissions, perms)
		}
		return req
	}

	t.Run("必须拒绝的", func(t *testing.T) {
		for _, deny := range []string{
			"",                  // ⭐ header 缺失 —— 最重要的一条
			"content:adult",     // 有权限但不是这一条
			"user:read",         // 相近但不同
			"user:manage:extra", // ⛔ 不得被前缀匹配放过
			"user:man",          // ⛔ 不得被子串匹配放过
			"USER:MANAGE",       // ⛔ 大小写不同即不同 (精确匹配)
			"content:*",         // ⛔ 部分通配不生效
			",,,",               // 全是分隔符
		} {
			if err := requireAdmin(mk(deny)); err == nil {
				t.Errorf("permissions=%q 应被拒绝", deny)
			} else if connect.CodeOf(err) != connect.CodePermissionDenied {
				t.Errorf("permissions=%q 应返回 PermissionDenied, 实际 %v", deny, connect.CodeOf(err))
			}
		}
	})

	t.Run("必须放行的", func(t *testing.T) {
		for _, allow := range []string{
			"user:manage",
			"*",
			"content:adult,user:manage",
			" user:manage , content:adult ", // 容忍空白
		} {
			if err := requireAdmin(mk(allow)); err != nil {
				t.Errorf("permissions=%q 应被放行, 实际 %v", allow, err)
			}
		}
	})
}
