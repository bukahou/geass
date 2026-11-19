package shared

import "testing"

func TestClampLimit(t *testing.T) {
	ptr := func(v int) *int { return &v }
	for _, tc := range []struct {
		in   *int
		want int32
	}{{nil, 10}, {ptr(0), 10}, {ptr(-5), 10}, {ptr(3), 3}, {ptr(50), 50}, {ptr(51), 50}, {ptr(4294967296), 50}, {ptr(1 << 62), 50}} {
		if got := ClampLimit(tc.in, 10, 50); got != tc.want {
			t.Errorf("ClampLimit(%v) = %d, 期望 %d", tc.in, got, tc.want)
		}
	}
}

// 页码换算不得溢出成负数: 偏移超出上限的游标按从头开始。
func TestPageParams_偏移超大从头开始(t *testing.T) {
	c := EncodeOffsetCursor(1 << 40)
	page, size := PageParams(nil, &c)
	if page != 1 || size != defaultLimit {
		t.Errorf("超大偏移应得 page=1, 实际 page=%d size=%d", page, size)
	}
	ok := EncodeOffsetCursor(40)
	if page, _ := PageParams(nil, &ok); page != 3 {
		t.Errorf("对照: offset 40 / 20 应得第 3 页, 实际 %d", page)
	}
}
