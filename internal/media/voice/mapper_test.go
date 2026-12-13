package voice

import (
	"testing"
	"time"
)

// created_at 按 loc=Asia/Tokyo 读出的墙上时间 = UTC 墙上时间 (与视频各表同一约定): 给出去的时刻按 UTC 解读。
// 阳性对照: 不换算直接取会早 9 小时; 零值不给。
func TestVoiceToProto_入库时刻按UTC墙上时间(t *testing.T) {
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	read := time.Date(2026, 12, 8, 20, 47, 12, 0, tokyo)
	want := time.Date(2026, 12, 8, 20, 47, 12, 0, time.UTC)
	got := voiceToProto(&Voice{ID: 1, CreatedAt: read}).GetCreatedAt()
	if got == nil || !got.AsTime().Equal(want) {
		t.Fatalf("应 %v, 实际 %v", want, got)
	}
	if want.Sub(read) != 9*time.Hour {
		t.Fatalf("对照失效: 不换算应早 9 小时, 实际差 %v", want.Sub(read))
	}
	if voiceToProto(&Voice{ID: 2}).GetCreatedAt() != nil {
		t.Fatal("没有入库时刻时不给")
	}
}
