package clip

import (
	"context"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
)

// 落库测试: created_at 是 datetime, 入库脚本在 UTC 会话里写入 —— 读回来经 mapper 的 created_at 应是写入的那一刻。
// (按 DSN 的 loc=Asia/Tokyo 直接解释会早 9 小时; 其余五张 datetime 表同一个写法、同一个换算。)
func TestDB_入库时刻是写入的那一刻(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "clip")
	mediatest.InsertLikeIngestScript(t, db, "INSERT INTO clip (id, title, media_folder) VALUES (1, 'c', '/c/')")
	c, err := NewRepository(db).GetByID(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	mediatest.CheckWrittenJustNow(t, "clip", clipToProto(c).GetCreatedAt())
}
