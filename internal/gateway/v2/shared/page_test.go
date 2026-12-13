package shared

import (
	"encoding/base64"
	"testing"

	"connectrpc.com/connect"
)

func TestLimit_归一化(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		name string
		in   *int
		want int
	}{
		{"nil 用默认", nil, 20},
		{"0 用默认", n(0), 20},
		{"负数用默认", n(-5), 20},
		{"正常值原样", n(30), 30},
		{"超上限压到 50 而不是报错", n(999), 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ResolveLimit(c.in); got != c.want {
				t.Errorf("want %d, got %d", c.want, got)
			}
		})
	}
}

// ⭐ 游标是【不透明】的: 客户端拿到什么就带回什么, 服务端能原样解回来。
func TestCursor_往返(t *testing.T) {
	for _, off := range []int{20, 40, 1000} {
		c := EncodeOffsetCursor(off)
		if c == "" {
			t.Fatalf("offset=%d 应产生游标", off)
		}
		if got := DecodeOffsetCursor(c); got != off {
			t.Errorf("往返失败: want %d, got %d", off, got)
		}
	}
	// offset<=0 不产生游标 —— 契约: 没有下一页就省略字段
	if EncodeOffsetCursor(0) != "" {
		t.Error("⛔ offset=0 不应产生游标")
	}
}

// ⚠️ 坏游标的正确表现是【从头开始】, ⛔ 不是报错 ——
// 报错会让客户端卡在一个再也翻不动的页面上, 而用户手改 URL、
// 版本换代都会产生坏游标。
func TestCursor_坏游标回落到从头而不是报错(t *testing.T) {
	for _, bad := range []string{"不是base64", "!!!!", "YWJj", "e30"} {
		if got := DecodeOffsetCursor(bad); got != 0 {
			t.Errorf("坏游标 %q 应回落到 0, got %d", bad, got)
		}
	}
}

// ⭐ 这条钉的是"最后一页不给游标"。
// 判据必须是 got == limit; 若写成 got > 0, 最后一页也会带游标,
// 客户端要多打一次空请求才知道到底了 —— 而那次请求不会报错, 没有任何症状。
func TestNextCursor_最后一页不给游标(t *testing.T) {
	lim := 20
	if c := NextCursor(&lim, nil, 20); c == "" {
		t.Error("⛔ 拿满一页时必须给下一页游标")
	}
	if c := NextCursor(&lim, nil, 19); c != "" {
		t.Errorf("⛔ 未拿满说明到底了, 不该给游标; got %q", c)
	}
	if c := NextCursor(&lim, nil, 0); c != "" {
		t.Errorf("⛔ 空结果不该给游标; got %q", c)
	}
}

func TestNextCursor_逐页递进(t *testing.T) {
	lim := 20
	c1 := NextCursor(&lim, nil, 20)
	if DecodeOffsetCursor(c1) != 20 {
		t.Fatalf("第一页之后 offset 应为 20, got %d", DecodeOffsetCursor(c1))
	}
	c2 := NextCursor(&lim, &c1, 20)
	if DecodeOffsetCursor(c2) != 40 {
		t.Errorf("第二页之后 offset 应为 40, got %d", DecodeOffsetCursor(c2))
	}
}

func TestPageParams_翻译成下游的页码(t *testing.T) {
	lim := 20
	// 第一页
	if p, s := PageParams(&lim, nil); p != 1 || s != 20 {
		t.Errorf("第一页: want (1,20), got (%d,%d)", p, s)
	}
	// 第二页
	c := EncodeOffsetCursor(20)
	if p, s := PageParams(&lim, &c); p != 2 || s != 20 {
		t.Errorf("第二页: want (2,20), got (%d,%d)", p, s)
	}
	// 第三页
	c2 := EncodeOffsetCursor(40)
	if p, _ := PageParams(&lim, &c2); p != 3 {
		t.Errorf("第三页: want page=3, got %d", p)
	}
}

// ⭐ 季度串的翻译只在 shared 发生。
// 若 handler 自己拼中文季度, "秋"与"秋季"这类差异会让某个季度永远查不到数据,
// 而那不会报错 —— 只是返回空列表。
func TestSeason_键往返(t *testing.T) {
	cases := []struct {
		year   int
		season string
		key    string
	}{
		{2026, "summer", "2026夏"},
		{2026, "spring", "2026春"},
		{2025, "autumn", "2025秋"},
		{2025, "winter", "2025冬"},
	}
	for _, c := range cases {
		if got := SeasonKey(c.year, c.season); got != c.key {
			t.Errorf("SeasonKey(%d,%s): want %q, got %q", c.year, c.season, c.key, got)
		}
		y, s, ok := ParseSeasonKey(c.key)
		if !ok || y != c.year || s != c.season {
			t.Errorf("ParseSeasonKey(%q): want (%d,%s,true), got (%d,%s,%v)", c.key, c.year, c.season, y, s, ok)
		}
	}
}

// 非法季度必须返回空串, ⛔ 不能拼出一个查不到的键 ——
// 那会让调用方以为查询成功但没有数据。
func TestSeason_非法输入返回空而不是坏键(t *testing.T) {
	for _, bad := range []string{"", "fall", "夏", "SUMMERX"} {
		if got := SeasonKey(2026, bad); got != "" {
			t.Errorf("非法季度 %q 应返回空串, got %q", bad, got)
		}
	}
	// 大小写不敏感 —— 契约里是小写, 但容错不花钱
	if SeasonKey(2026, "SUMMER") != "2026夏" {
		t.Error("季度应大小写不敏感")
	}
}

func TestSeason_解析容错(t *testing.T) {
	for _, bad := range []string{"", "2026", "abcd夏", "20265"} {
		if _, _, ok := ParseSeasonKey(bad); ok {
			t.Errorf("%q 不应解析成功", bad)
		}
	}
}

// 新到旧排序: 2026夏 > 2026春 > 2025秋
func TestSeason_排序键(t *testing.T) {
	a := SeasonSortKey(2026, "summer")
	b := SeasonSortKey(2026, "spring")
	c := SeasonSortKey(2025, "autumn")
	if !(a > b && b > c) {
		t.Errorf("排序应为 2026夏 > 2026春 > 2025秋, got %d %d %d", a, b, c)
	}
}

// 严格版: 不合法的 limit / cursor 返回 400, ⛔ 不回落默认值; 合法的与 PageParams 同一换算。
// 游标只能接着同一查询 (同一规范串 + 同一页大小) 用。
func TestStrictPageParams(t *testing.T) {
	n := func(v int) *int { return &v }
	const q = "av|filter-a"
	// next 取一页 (拿满) 后给出的下一页游标
	next := func(limit *int, cursor *string, query string) *string {
		t.Helper()
		p, err := StrictPageParams(limit, cursor, query)
		if err != nil {
			t.Fatalf("取页失败: %v", err)
		}
		c := p.NextCursor(int(p.PageSize))
		if c == nil {
			t.Fatal("拿满一页应给出下一页游标")
		}
		return c
	}
	first := next(nil, nil, q)
	second := next(nil, first, q)
	ok := []struct {
		limit      *int
		cursor     *string
		page, size int32
	}{
		{nil, nil, 1, 20},
		{n(1), nil, 1, 1},
		{n(50), nil, 1, 50},
		{nil, first, 2, 20},
		{n(20), second, 3, 20}, // limit 不给与给默认值是同一查询
	}
	for _, c := range ok {
		p, err := StrictPageParams(c.limit, c.cursor, q)
		if err != nil || p.Page != c.page || p.PageSize != c.size {
			t.Errorf("%v/%v: 应 (%d,%d), 实际 (%d,%d) %v", c.limit, c.cursor, c.page, c.size, p.Page, p.PageSize, err)
		}
		// 与宽松版同一换算
		if lp, lz := PageParams(c.limit, c.cursor); lp != p.Page || lz != p.PageSize {
			t.Errorf("%v/%v: 严格版 (%d,%d) 与宽松版 (%d,%d) 不一致", c.limit, c.cursor, p.Page, p.PageSize, lp, lz)
		}
	}
	// 没拿满 = 最后一页, 不给游标
	if p, _ := StrictPageParams(nil, nil, q); p.NextCursor(19) != nil {
		t.Error("没拿满一页不应给下一页游标")
	}

	s := func(v string) *string { return &v }
	keyed := base64.RawURLEncoding.EncodeToString([]byte(`{"k":"x","i":3}`))
	zero := base64.RawURLEncoding.EncodeToString([]byte(`{"o":0}`))
	bad := []struct {
		name   string
		limit  *int
		cursor *string
		query  string
	}{
		{"limit 0", n(0), nil, q},
		{"limit -1", n(-1), nil, q},
		{"limit 51", n(51), nil, q},
		{"乱写", nil, s("abc"), q},
		{"空串", nil, s(""), q},
		{"带排序键的游标", nil, s(keyed), q},
		{"offset 0", nil, s(zero), q},
		{"宽松端点的游标 (没有查询摘要)", nil, s(EncodeOffsetCursor(20)), q},
		{"换了查询", nil, first, "av|filter-b"},
		{"翻页时换了 limit (整除也不行)", n(10), first, q},
		{"翻页时换了 limit", n(30), first, q},
	}
	for _, c := range bad {
		if _, err := StrictPageParams(c.limit, c.cursor, c.query); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s 应 400, 实际 %v", c.name, err)
		}
	}
	// 严格游标拿到宽松端点照旧按 offset 读 (宽松端点不改)
	if p, z := PageParams(nil, first); p != 2 || z != 20 {
		t.Errorf("宽松端点读严格游标: 应 (2,20), 实际 (%d,%d)", p, z)
	}
}
