package shared

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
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

// ⭐ 入库时刻是时刻语义: 原样给 UTC (序列化以 Z 结尾), 客户端按设备时区显示; ⛔ 不按站点时区截成日期。
// 浏览卡片与「我的」里的卡 (history / favorite 补全) 同一出处, 两条路径都要带; 音声 (按集) 与视频同样给。
func TestCard_入库时刻给UTC时刻(t *testing.T) {
	at := time.Date(2026, 12, 7, 5, 36, 23, 0, time.UTC)
	ts := timestamppb.New(at)
	cards := map[string]api.MediaCard{
		"浏览":   CardFromClip(&clipv1.Clip{Id: 1, CreatedAt: ts}),
		"历史":   CardFromHistoryInfo(api.MediaTypeClip, 1, &historyv1.MediaInfo{AddedAt: ts}),
		"收藏":   CardFromFavoriteInfo(api.MediaTypeClip, 1, &favoritev1.MediaInfo{AddedAt: ts}),
		"音声浏览": CardFromVoice(&voicev1.Voice{Id: 1, CreatedAt: ts}),
		"音声历史": CardFromHistoryInfo(api.MediaTypeVoice, 1, &historyv1.MediaInfo{AddedAt: ts}),
		"音声收藏": CardFromFavoriteInfo(api.MediaTypeVoice, 1, &favoritev1.MediaInfo{AddedAt: ts}),
	}
	for name, c := range cards {
		if c.AddedAt == nil || !c.AddedAt.Equal(at) {
			t.Fatalf("%s: addedAt 应为 %v, 实际 %v", name, at, c.AddedAt)
		}
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"addedAt":"2026-12-07T05:36:23Z"`) {
			t.Errorf("%s: 应序列化成 UTC 的 RFC3339, 实际 %s", name, b)
		}
	}
	if c := CardFromVoice(&voicev1.Voice{Id: 1}); c.AddedAt != nil {
		t.Errorf("音声没有入库时刻时应省略, 实际 %v", c.AddedAt)
	}
	if c := CardFromClip(&clipv1.Clip{Id: 1}); c.AddedAt != nil {
		t.Errorf("没有入库时刻时应省略, 实际 %v", c.AddedAt)
	}
}
