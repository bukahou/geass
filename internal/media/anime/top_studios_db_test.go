package anime

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 工作室排名的最近更新 —— 日期与计数同一批作品 (按字面包含: 联合制作那部的首播日也算进各家),
// 一部有首播日的都没有的排最后; 同日按部数, 再按名字。默认顺序不受日期影响。
func TestDB_工作室排名_最近更新(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "anime_tags", "anime")
	rows := []struct {
		id      int64
		studio  string
		release any
	}{
		{1, "MAPPA", "2020-01-01"},
		{2, "MAPPA × WIT STUDIO", "2026-11-27"},
		{3, "WIT STUDIO", "2019-05-05"},
		{4, "Bones", nil},
		{5, "Bones", nil},
		{6, "A-1", "2026-11-27"},
	}
	for _, r := range rows {
		err := db.Table("anime").Create(map[string]any{
			"id": r.id, "title_cn": fmt.Sprintf("a%03d", r.id), "cover_url": "c.jpg", "media_folder": fmt.Sprintf("/anime/%d/", r.id),
			"studio": r.studio, "season": "2020夏", "release_date": r.release, "created_at": "2026-12-01 23:30:00",
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", r.id, err)
		}
	}
	repo := NewRepository(db)
	names := func(order shared.FacetOrder) ([]string, map[string]string) {
		t.Helper()
		got, err := repo.ListTopStudios(context.Background(), 100, order)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(got))
		dates := map[string]string{}
		for _, s := range got {
			out = append(out, fmt.Sprintf("%s:%d", s.Studio, s.Count))
			if s.Latest != nil {
				dates[s.Studio] = s.Latest.In(time.FixedZone("JST", 9*3600)).Format(time.DateOnly)
			}
		}
		return out, dates
	}
	latest, dates := names(shared.FacetOrderLatest)
	if want := []string{"MAPPA:2", "WIT STUDIO:2", "A-1:1", "MAPPA × WIT STUDIO:1", "Bones:2"}; !reflect.DeepEqual(latest, want) {
		t.Fatalf("最近更新\n实际 %v\n应为 %v", latest, want)
	}
	if want := map[string]string{"MAPPA": "2026-11-27", "WIT STUDIO": "2026-11-27", "A-1": "2026-11-27", "MAPPA × WIT STUDIO": "2026-11-27"}; !reflect.DeepEqual(dates, want) {
		t.Fatalf("最新首播日\n实际 %v\n应为 %v (Bones 没有)", dates, want)
	}
	count, _ := names(shared.FacetOrderCount)
	if want := []string{"Bones:2", "MAPPA:2", "WIT STUDIO:2", "A-1:1", "MAPPA × WIT STUDIO:1"}; !reflect.DeepEqual(count, want) {
		t.Fatalf("部数顺序\n实际 %v\n应为 %v", count, want)
	}
}
