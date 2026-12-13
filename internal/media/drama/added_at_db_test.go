package drama

import (
	"context"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
)

// 落库测试: drama 的 created_at 是 timestamp (存的是时刻本身), 入库脚本在 UTC 会话里写入 ——
// 读回来经 mapper 的 created_at 应是写入的那一刻, ⛔ 不做 datetime 那种按 UTC 重新解释 (那样会晚 9 小时)。
func TestDB_入库时刻是写入的那一刻(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "drama")
	mediatest.InsertLikeIngestScript(t, db, "INSERT INTO drama (id, title_cn, cover_url, media_folder) VALUES (1, 'd', 'c.jpg', '/drama/1/')")
	d, err := NewRepository(db).GetByID(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	mediatest.CheckWrittenJustNow(t, "drama", dramaToProto(d).GetCreatedAt())
}
