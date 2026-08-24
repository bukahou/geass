package shared

import "testing"

func TestResolvePage(t *testing.T) {
	i32 := func(v int32) *int32 { return &v }

	cases := []struct {
		name          string
		page          *int32
		pageSize      *int32
		wantP, wantPS int32
	}{
		{"全缺省", nil, nil, 1, 20},
		{"正常值原样返回", i32(3), i32(50), 3, 50},
		{"page 非正数回落默认", i32(0), i32(10), 1, 10},
		{"page 负数回落默认", i32(-5), i32(10), 1, 10},
		{"pageSize 非正数回落默认", i32(2), i32(0), 2, 20},
		// 无上限时 pageSize 会被原样带到 DB —— 免认证即可触发全表扫描 + 大结果集序列化
		{"pageSize 超上限截断", i32(1), i32(100000), 1, 100},
		{"pageSize 恰好等于上限不截断", i32(1), i32(100), 1, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, ps := ResolvePage(c.page, c.pageSize)
			if p != c.wantP || ps != c.wantPS {
				t.Fatalf("got (%d, %d), want (%d, %d)", p, ps, c.wantP, c.wantPS)
			}
		})
	}
}
