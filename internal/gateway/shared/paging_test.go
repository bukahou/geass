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
		// 无上限时 pageSize 会被原样带到 DB —— 免认证即可触发全表扫描 + 大结果集序列化。
		// 用 MaxPageSize 而非字面量: 上限是个会随 gateway 内存 limit 调整的运维参数,
		// 写死会让每次调参都伴随一次"测试红了"的假警报。
		{"pageSize 超上限截断", i32(1), i32(100000), 1, MaxPageSize},
		{"pageSize 恰好等于上限不截断", i32(1), i32(MaxPageSize), 1, MaxPageSize},
		{"pageSize 比上限大 1 也截断", i32(1), i32(MaxPageSize + 1), 1, MaxPageSize},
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

// TestMaxPageSizeStaysInSaneRange 守住上限本身的取值区间。
//
// 上面那组用例改用 MaxPageSize 之后, 单靠它们无法发现"有人把上限调成 100000"——
// 因为断言会跟着一起变。这条独立守住区间:
//
//	下界 20: 低于默认 pageSize 就意味着默认值本身会被截断, 属配置自相矛盾。
//	上界 50: 压测实测 pageSize=100 (响应体约 76KB) 在 ~130 req/s 下把 gateway
//	         打到 OOMKilled (内存 limit 256Mi)。前端实际用到的最大值是 40。
//
// 要往上调, 先确认 gateway 的内存 limit 跟着涨了, 然后连同这里的上界一起改。
func TestMaxPageSizeStaysInSaneRange(t *testing.T) {
	if MaxPageSize < DefaultPageSize {
		t.Errorf("MaxPageSize=%d 小于 DefaultPageSize=%d, 默认值会被自己的上限截断", MaxPageSize, DefaultPageSize)
	}
	if MaxPageSize > 50 {
		t.Errorf("MaxPageSize=%d 超过 50 —— 实测该量级会把 gateway 压到 OOM, 调高前请先确认内存 limit", MaxPageSize)
	}
}
