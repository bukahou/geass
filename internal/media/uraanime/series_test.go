package uraanime

import (
	"reflect"
	"testing"
	"time"
)

// 纯函数: 门槛按全部卷、任一卷命中就出整个系列、位置 = 第一次出现、命中卷数累计;
// 卡片的封面按 Newest 名次取最新三卷, 第一卷按卷内顺序 (输入顺序) 取。
func TestBuildSeriesList(t *testing.T) {
	d := func(y, m, day int) time.Time { return time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC) }
	// 卷内顺序 (仓储已排好): 甲 = 12, 11, 13; 乙 = 22, 21; 丁只有一卷
	vols := []SeriesVolume{
		{ID: 12, Raw: "甲", Cover: "/12.jpg", Maker: "旧", Year: 2019, ReleaseDate: d(2019, 1, 1), Newest: 3},
		{ID: 22, Raw: " 乙 ", Cover: "/22.jpg", Year: 2023, ReleaseDate: d(2023, 3, 1), Newest: 2},
		{ID: 11, Raw: "甲", Cover: "", Maker: "旧", Year: 2020, ReleaseDate: d(2020, 5, 1), Newest: 2},
		{ID: 41, Raw: "丁", Cover: "/41.jpg", Year: 2022, ReleaseDate: d(2022, 1, 1), Newest: 1},
		{ID: 13, Raw: "甲", Cover: "/13.jpg", Maker: "新", Year: 2021, ReleaseDate: d(2021, 7, 1), Newest: 1},
		{ID: 21, Raw: "乙", Cover: "/21.jpg", Year: 2024, ReleaseDate: d(2024, 3, 1), Newest: 1},
		{ID: 14, Raw: "甲", Cover: "/14.jpg", Newest: 4}, // 没有发行日
	}
	// 命中顺序 (ListByFilter 的顺序): 51 没有系列名, 41 的系列只有一卷 → 单卷
	matches := []FilterMatch{{ID: 21, Raw: "乙"}, {ID: 51}, {ID: 11, Raw: "甲"}, {ID: 41, Raw: "丁"}, {ID: 22, Raw: " 乙 "}, {ID: 14, Raw: "甲"}}
	got := buildSeriesList(vols, matches)

	want := SeriesList{
		Items: []SeriesListItem{
			{Series: &SeriesCard{Series: "乙", VolumeCount: 2, MatchedCount: 2, CoverURLs: []string{"/21.jpg", "/22.jpg"},
				FirstYear: 2023, LastYear: 2024, LatestRelease: d(2024, 3, 1), FirstVolumeID: 22}},
			{SingleID: 51},
			{Series: &SeriesCard{Series: "甲", VolumeCount: 4, MatchedCount: 2, CoverURLs: []string{"/13.jpg", "/12.jpg", "/14.jpg"},
				Maker: "新", FirstYear: 2019, LastYear: 2021, LatestRelease: d(2021, 7, 1), FirstVolumeID: 12}},
			{SingleID: 41},
		},
		SeriesTotal: 2, SingleTotal: 2,
	}
	if !reflect.DeepEqual(got, want) {
		for i, it := range got.Items {
			t.Logf("实际 %d: %+v %+v", i, it.SingleID, it.Series)
		}
		t.Fatalf("合并结果不对: 系列 %d 单卷 %d", got.SeriesTotal, got.SingleTotal)
	}
}

// 没有命中 = 空列表; 命中的卷不在系列名单里 (没有系列名) 一律是单卷。
func TestBuildSeriesList_边界(t *testing.T) {
	if got := buildSeriesList(nil, nil); len(got.Items) != 0 || got.SeriesTotal != 0 || got.SingleTotal != 0 {
		t.Errorf("没有命中应为空, 实际 %+v", got)
	}
	got := buildSeriesList(nil, []FilterMatch{{ID: 1, Raw: "甲"}, {ID: 2, Raw: "甲"}})
	if got.SeriesTotal != 0 || got.SingleTotal != 2 {
		t.Errorf("系列名单里没有的系列 (全表不到两卷) 应是单卷, 实际 %+v", got)
	}
}
