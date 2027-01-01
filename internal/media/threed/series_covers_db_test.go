package threed

import (
	"context"
	"slices"
	"testing"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 系列的一叠封面 = 最新三卷 —— 发布日倒序, 同日卷号大的在前 (⛔ 不看 id), 没有发布日的排最后, 没有封面的跳过。
func TestDB_系列封面_最新在前(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "threed_tags", "threed")
	for _, v := range []struct {
		id      int64
		vol     int
		release string
		cover   string
	}{
		{1, 5, "", "/t/5.jpg"}, // 没有发布日
		{2, 4, "2025-12-30", "/t/4.jpg"},
		{3, 3, "2025-12-30", "/t/3.jpg"}, // 与第 4 卷同日, id 更大
		{4, 2, "2025-12-31", ""},         // 最新, 但没有封面
		{5, 1, "2025-09-05", "/t/1.jpg"},
	} {
		err := db.Table("threed").Create(map[string]any{
			"id": v.id, "title": "t", "media_folder": "/t/", "series": "Aria", "volume": v.vol,
			"release_date": mediatest.NullIfEmpty(v.release), "cover_url": mediatest.NullIfEmpty(v.cover),
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", v.id, err)
		}
	}
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.test"))
	stats, err := svc.ListFacetStats(context.Background(), shared.DimSeries, "", 0, shared.FacetOrderCount)
	if err != nil || len(stats) != 1 {
		t.Fatalf("应只有一个系列: %+v / %v", stats, err)
	}
	want := []string{"https://cdn.test/t/4.jpg", "https://cdn.test/t/3.jpg", "https://cdn.test/t/1.jpg"}
	if s := stats[0]; s.Count != 5 || !slices.Equal(s.Images, want) || s.Image != want[0] {
		t.Errorf("%d 卷, 封面 %v 配图 %s, 期望 5 卷 %v %s", s.Count, s.Images, s.Image, want, want[0])
	}
}
