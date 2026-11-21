package shared

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// ⭐ 发售日是日期语义, DB 存 JST 当天 00:00, 转成 Timestamp 后是 UTC 前一天 15:00。
// 按 UTC 格式化会整整早一天 —— 1 月 1 日的作品会显示成上一年的 12 月 31 日。
func TestDateOf_按JST格式化_元旦不能变成前一天(t *testing.T) {
	jan1JST := time.Date(2026, 1, 1, 0, 0, 0, 0, SiteZone) // = 2025-12-31 15:00 UTC
	got := DateOf(timestamppb.New(jan1JST))
	if got == nil || *got != "2026-01-01" {
		t.Fatalf("应为 2026-01-01, 实际 %v —— 若为 2025-12-31 说明按 UTC 格式化了", deref(got))
	}
}

func TestDateOf_无效或零值返回nil(t *testing.T) {
	if DateOf(nil) != nil {
		t.Fatal("nil 应返回 nil")
	}
	if DateOf(timestamppb.New(time.Time{})) != nil {
		t.Fatal("零值时间应返回 nil, 否则会显示 0001-01-01")
	}
}

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}
