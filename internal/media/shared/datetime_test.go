package shared

import (
	"testing"
	"time"
)

// driver 按 loc=Asia/Tokyo 读出的墙上时间 "2026-12-07 05:36:23" 应还原成 05:36:23Z (入库脚本按 UTC 写入);
// 与 driver 用哪个 loc 无关 (换成 UTC 读也得同一个时刻)。
// 阳性对照: 不经换算直接取时刻, 会早 9 小时。
func TestDatetimeUTC_墙上时间按UTC解释(t *testing.T) {
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 7, 5, 36, 23, 0, time.UTC)
	for _, loc := range []*time.Location{tokyo, time.UTC} {
		read := time.Date(2026, 12, 7, 5, 36, 23, 0, loc)
		if got := DatetimeUTC(read); !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("loc=%s: 应 %v, 实际 %v", loc, want, got)
		}
	}
	if raw := time.Date(2026, 12, 7, 5, 36, 23, 0, tokyo); want.Sub(raw) != 9*time.Hour {
		t.Fatalf("对照失效: 不换算应早 9 小时, 实际差 %v", want.Sub(raw))
	}
	if got := DatetimeUTC(time.Time{}); !got.IsZero() {
		t.Errorf("零值应原样返回, 实际 %v", got)
	}
}
