package uraanime

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/mediatest"
	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 系列合并列表 (ListSeriesByFilter)。
//
// 装置 (卷内顺序按「卷号 → 发行日 → id, 空值排同级最后」):
//
//	甲 3 卷: 12 (1 巻, 2019) → 11 (2 巻, 2020, 没有封面) → 13 (无卷号, 2021)
//	乙 2 卷: 22 (无卷号, 2023) → 21 (无卷号, 2024)          —— 按 id 排是 21 在前
//	丙 3 卷: 32 (1 巻, 2018) → 31 (1 巻, 无发行日) → 33 (2 巻, 无发行日) —— 发行日空值若排在前, 31 会成为第一卷
//	丁 1 卷: 41 → 单卷;  51 (series NULL)、52 (series 空串) → 单卷
type seriesWork struct {
	id     int64
	series any // nil = NULL
	vol    int // 0 = NULL
	rd     string
	added  int // created_at = 2026-01-01 00:00 + added 小时
	maker  string
	cover  string
	tags   []int64
}

var seriesWorks = []seriesWork{
	{11, "甲", 2, "2020-05-01", 3, "M甲旧", "", []int64{1}},
	{12, "甲", 1, "2019-01-01", 1, "M甲旧", "/u/12.jpg", []int64{2}},
	{13, "甲", 0, "2021-07-01", 9, "M甲新", "/u/13.jpg", nil},
	{21, "乙", 0, "2024-03-01", 5, "", "/u/21.jpg", []int64{1}},
	{22, "乙", 0, "2023-03-01", 5, "", "/u/22.jpg", []int64{1, 2}},
	{31, "丙", 1, "", 2, "", "/u/31.jpg", []int64{3}},
	{32, "丙", 1, "2018-01-01", 4, "M丙", "/u/32.jpg", nil},
	{33, "丙", 2, "", 10, "", "/u/33.jpg", []int64{1, 3}},
	{41, "丁", 1, "2022-01-01", 6, "M丁", "/u/41.jpg", []int64{1}},
	{51, nil, 0, "2025-01-01", 8, "", "/u/51.jpg", []int64{2}},
	{52, "", 0, "", 7, "", "/u/52.jpg", []int64{3}},
}

const seriesTestCDN = "https://cdn.test"

func openSeriesFixture(t *testing.T) (*gorm.DB, Repository, Service) {
	t.Helper()
	return openSeriesFixtureOf(t, seriesWorks)
}

func openSeriesFixtureOf(t *testing.T, works []seriesWork) (*gorm.DB, Repository, Service) {
	t.Helper()
	db := mediatest.OpenCleanTables(t, "ura_anime_tags", "ura_anime")
	for _, w := range works {
		row := map[string]any{
			"id": w.id, "title_jp": fmt.Sprintf("s%03d", w.id), "cover_url": w.cover, "media_folder": "/u/",
			"series": w.series, "maker": mediatest.NullIfEmpty(w.maker), "volume": nil, "release_date": mediatest.NullIfEmpty(w.rd),
			"created_at": fmt.Sprintf("2026-01-01 %02d:00:00", w.added),
		}
		if w.vol > 0 {
			row["volume"] = w.vol
		}
		if err := db.Table("ura_anime").Create(row).Error; err != nil {
			t.Fatalf("插入 %d 失败: %v", w.id, err)
		}
		for _, tag := range w.tags {
			if err := db.Exec("INSERT INTO ura_anime_tags (ura_anime_id, tag_id) VALUES (?, ?)", w.id, tag).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	repo := NewRepository(db)
	return db, repo, NewService(repo, shared.NewURLBuilder(seriesTestCDN))
}

// keysOf 一页的项写成可比较的串: 系列 "甲×命中卷数", 单卷 "#id"。
func keysOf(p *SeriesPage) []string {
	out := make([]string, 0, len(p.Items))
	for _, it := range p.Items {
		if it.Series != nil {
			out = append(out, fmt.Sprintf("%s×%d", it.Series.Series, it.Series.MatchedCount))
		} else {
			out = append(out, fmt.Sprintf("#%d", it.Single.ID))
		}
	}
	return out
}

// 手算的期望: 系列判定 (全表两卷以上, 一卷的系列与没有系列名的是单卷)、任一卷命中就出整个系列、命中卷数、
// 位置取命中卷里排在最前的那一卷 (含发行日空值排最后)。
func TestDB_系列合并_手算期望(t *testing.T) {
	_, _, svc := openSeriesFixture(t)
	ctx := context.Background()
	cases := []struct {
		name          string
		f             shared.Filter
		want          []string
		series, singl int
	}{
		{"不筛, 入库倒序", shared.Filter{Sort: shared.SortAdded}, []string{"丙×3", "甲×3", "#51", "#52", "#41", "乙×2"}, 3, 3},
		{"不筛, 发布倒序 (无发行日的单卷排最后)", shared.Filter{Sort: shared.SortReleased}, []string{"#51", "乙×2", "#41", "甲×3", "丙×3", "#52"}, 3, 3},
		{"题材 1, 发布倒序 (丙只命中无发行日的一卷 → 最后)", shared.Filter{Sort: shared.SortReleased, TagIDs: []int64{1}}, []string{"乙×2", "#41", "甲×1", "丙×1"}, 3, 1},
		{"题材 1, 入库倒序", shared.Filter{Sort: shared.SortAdded, TagIDs: []int64{1}}, []string{"丙×1", "#41", "乙×2", "甲×1"}, 3, 1},
		{"年份 2018 / 2020", shared.Filter{Sort: shared.SortAdded, Years: []int{2018, 2020}}, []string{"丙×1", "甲×1"}, 2, 0},
		{"维度: 制作 M甲旧", shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: shared.DimMaker, Value: "M甲旧"}}}, []string{"甲×2"}, 1, 0},
		{"维度: 一卷的系列 丁 → 单卷", shared.Filter{Sort: shared.SortAdded, Facets: []shared.FacetCond{{Dim: shared.DimSeries, Value: "丁"}}}, []string{"#41"}, 0, 1},
		{"年份未知, 发布倒序", shared.Filter{Sort: shared.SortReleased, YearUnknown: true}, []string{"#52", "丙×2"}, 1, 1},
		{"没有题材", shared.Filter{Sort: shared.SortAdded, NoTags: true}, []string{"甲×1", "丙×1"}, 2, 0},
	}
	for _, c := range cases {
		p, err := svc.ListSeriesByFilter(ctx, c.f, 1, 100)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := keysOf(p); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n 实际 %v\n 期望 %v", c.name, got, c.want)
		}
		if p.SeriesTotal != c.series || p.SingleTotal != c.singl {
			t.Errorf("%s: 系列 / 单卷应 %d / %d, 实际 %d / %d", c.name, c.series, c.singl, p.SeriesTotal, p.SingleTotal)
		}
	}
}

// 系列卡片 (按全部卷算, 与命中无关): 卷数、最新三卷的封面 (跳过没有封面的)、卷内顺序的第一卷、最新一卷的制作、年份跨度、最晚发行日。
func TestDB_系列合并_卡片(t *testing.T) {
	_, _, svc := openSeriesFixture(t)
	p, err := svc.ListSeriesByFilter(context.Background(), shared.Filter{Sort: shared.SortAdded, TagIDs: []int64{1}}, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	type card struct {
		Vol, Matched int
		Covers       []string
		First        int64
		Maker        string
		Y1, Y2       int
		Latest       string
	}
	got := map[string]card{}
	for _, it := range p.Items {
		if c := it.Series; c != nil {
			latest := ""
			if !c.LatestRelease.IsZero() {
				latest = c.LatestRelease.Format("2006-01-02")
			}
			got[c.Series] = card{c.VolumeCount, c.MatchedCount, c.CoverURLs, c.FirstVolumeID, c.Maker, c.FirstYear, c.LastYear, latest}
		}
	}
	u := func(ids ...int) []string {
		out := []string{}
		for _, id := range ids {
			out = append(out, fmt.Sprintf("%s/u/%d.jpg", seriesTestCDN, id))
		}
		return out
	}
	want := map[string]card{
		"甲": {3, 1, u(13, 12), 12, "M甲新", 2019, 2021, "2021-07-01"},
		"乙": {2, 2, u(21, 22), 22, "", 2023, 2024, "2024-03-01"},
		"丙": {3, 1, u(32, 33, 31), 32, "M丙", 2018, 2018, "2018-01-01"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("系列卡片\n 实际 %+v\n 期望 %+v", got, want)
	}
}

// 最新那天同时发了几卷: 卷号大的在前 (没有卷号的排在同日最后), ⛔ 不看 id —— id 是入库先后, 与卷号常常相反。
// 系列卡片与维度统计 (top-facets) 露的是同一叠封面, 制作、单张配图也是同一卷的。
func TestDB_系列合并_同日发布比卷号(t *testing.T) {
	_, _, svc := openSeriesFixtureOf(t, []seriesWork{
		{74, "戊", 1, "2024-06-28", 1, "M1", "/u/74.jpg", nil},
		{73, "戊", 2, "2024-06-28", 1, "M2", "/u/73.jpg", nil},
		{75, "戊", 0, "2024-06-28", 1, "M0", "/u/75.jpg", nil},
		{76, "戊", 9, "2023-01-01", 1, "M9", "/u/76.jpg", nil}, // 卷号最大但发布得早: 发布日优先
	})
	ctx := context.Background()
	want := []string{seriesTestCDN + "/u/73.jpg", seriesTestCDN + "/u/74.jpg", seriesTestCDN + "/u/75.jpg"}

	p, err := svc.ListSeriesByFilter(ctx, shared.Filter{Sort: shared.SortAdded}, 1, 100)
	if err != nil || len(p.Items) != 1 || p.Items[0].Series == nil {
		t.Fatalf("应只有一个系列: %+v / %v", p, err)
	}
	if c := p.Items[0].Series; !slices.Equal(c.CoverURLs, want) || c.Maker != "M2" || c.FirstVolumeID != 74 {
		t.Errorf("系列卡片: 封面 %v 制作 %q 第一卷 %d, 期望 %v M2 74", c.CoverURLs, c.Maker, c.FirstVolumeID, want)
	}
	stats, err := svc.ListFacetStats(ctx, shared.DimSeries, "", 0, shared.FacetOrderCount)
	if err != nil || len(stats) != 1 {
		t.Fatalf("应只有一个取值: %+v / %v", stats, err)
	}
	if s := stats[0]; !slices.Equal(s.Images, want) || s.Image != want[0] || s.Maker != "M2" {
		t.Errorf("维度统计: 封面 %v 配图 %s 制作 %q, 期望 %v %s M2", s.Images, s.Image, s.Maker, want, want[0])
	}
}

// ⭐ 与其它端点交叉核对 (不手算): 对多组条件与两种排序,
//   - 合并结果 = ListByFilter 的顺序里把同一系列的卷并到第一次出现的位置 (系列名单由 SQL 另算: 全表两卷以上);
//   - 命中卷数 = ListByFilter 里这个系列的卷数; 系列数 / 单卷数与 SQL 另算的一致;
//   - 卷数 / 制作 / 年份跨度 / 封面 = 维度统计 (top-facets 的素材) 的系列项; 封面 = SQL 另排的最新三卷;
//     第一卷 = ListBySeries (by-facet) 的第一卷;
//   - 一页 2 项翻到底: 项数 = 去重数 = 总数, 与一次取完的顺序相同。
func TestDB_系列合并_与其它端点一致(t *testing.T) {
	db, repo, svc := openSeriesFixture(t)
	ctx := context.Background()

	// SQL 另算: 系列名单 (全表两卷以上) 与每卷的系列名
	type row struct {
		S string `gorm:"column:s"`
		N int    `gorm:"column:n"`
	}
	var groups []row
	if err := db.Raw("SELECT TRIM(series) AS s, COUNT(*) AS n FROM ura_anime WHERE series IS NOT NULL AND TRIM(series) <> '' GROUP BY TRIM(series)").Scan(&groups).Error; err != nil {
		t.Fatal(err)
	}
	volumeCount := map[string]int{}
	for _, g := range groups {
		volumeCount[g.S] = g.N
	}
	var seriesSQL, singlesSQL int64
	db.Raw("SELECT COUNT(*) FROM (SELECT TRIM(series) s FROM ura_anime WHERE series IS NOT NULL AND TRIM(series) <> '' GROUP BY TRIM(series) HAVING COUNT(*) >= 2) t").Scan(&seriesSQL)
	db.Raw("SELECT COUNT(*) FROM ura_anime WHERE series IS NULL OR TRIM(series) = '' OR TRIM(series) IN " +
		"(SELECT TRIM(series) FROM ura_anime WHERE series IS NOT NULL GROUP BY TRIM(series) HAVING COUNT(*) = 1)").Scan(&singlesSQL)
	if seriesSQL != 3 || singlesSQL != 3 {
		t.Fatalf("阳性对照: 装置里应有 3 个系列、3 部单卷, SQL 算出 %d / %d", seriesSQL, singlesSQL)
	}
	seriesOf := map[int64]string{}
	for _, w := range seriesWorks {
		if s, ok := w.series.(string); ok {
			seriesOf[w.id] = strings.TrimSpace(s)
		}
	}
	// 各系列最新三卷的封面: 空值排最后写成 IS NULL 键, 不引用被测的排序常量
	type coverRow struct {
		S     string `gorm:"column:s"`
		Cover string `gorm:"column:cover_url"`
	}
	var coverRows []coverRow
	if err := db.Raw("SELECT TRIM(series) AS s, cover_url FROM ura_anime WHERE series IS NOT NULL AND cover_url <> '' " +
		"ORDER BY release_date IS NULL, release_date DESC, volume IS NULL, volume DESC, id DESC").Scan(&coverRows).Error; err != nil {
		t.Fatal(err)
	}
	newestCovers := map[string][]string{}
	for _, r := range coverRows {
		if len(newestCovers[r.S]) < 3 {
			newestCovers[r.S] = append(newestCovers[r.S], seriesTestCDN+r.Cover)
		}
	}

	stats, err := svc.ListFacetStats(ctx, shared.DimSeries, "", 0, shared.FacetOrderCount)
	if err != nil {
		t.Fatal(err)
	}
	statOf := map[string]shared.FacetStat{}
	for _, s := range stats {
		statOf[s.Value] = s
	}

	filters := []shared.Filter{
		{}, {TagIDs: []int64{1}}, {TagIDs: []int64{3}}, {NoTags: true}, {Years: []int{2018, 2020, 2024}},
		{YearUnknown: true}, {Facets: []shared.FacetCond{{Dim: shared.DimMaker, Value: "M"}}}, {Facets: []shared.FacetCond{{Dim: shared.DimSeries, Value: "乙"}}}, {TagIDs: []int64{1, 2}},
	}
	for _, base := range filters {
		for _, sort := range []shared.FilterSort{shared.SortAdded, shared.SortReleased} {
			f := base
			f.Sort = sort
			name := fmt.Sprintf("%+v", f)

			plain, total, err := repo.ListByFilter(ctx, f, 0, 100)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			matched := map[string]int{}
			seen := map[string]bool{}
			wantSeries, wantSingles := 0, 0
			for _, u := range plain {
				s := seriesOf[u.ID]
				if volumeCount[s] < 2 {
					want = append(want, fmt.Sprintf("#%d", u.ID))
					wantSingles++
					continue
				}
				matched[s]++
				if !seen[s] {
					seen[s] = true
					want = append(want, "S:"+s)
					wantSeries++
				}
			}
			if int64(len(plain)) != total {
				t.Fatalf("%s: ListByFilter 应一页取完", name)
			}

			all, err := svc.ListSeriesByFilter(ctx, f, 1, 100)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, it := range all.Items {
				if it.Series == nil {
					got = append(got, fmt.Sprintf("#%d", it.Single.ID))
					continue
				}
				c := it.Series
				got = append(got, "S:"+c.Series)
				if c.MatchedCount != matched[c.Series] {
					t.Errorf("%s: %s 命中卷数应 %d, 实际 %d", name, c.Series, matched[c.Series], c.MatchedCount)
				}
				st := statOf[c.Series]
				if !slices.Equal(c.CoverURLs, st.Images) {
					t.Errorf("%s: %s 封面 %v 与维度统计 %v 不一致", name, c.Series, c.CoverURLs, st.Images)
				}
				if c.VolumeCount != volumeCount[c.Series] || c.VolumeCount != st.Count || c.Maker != st.Maker || c.FirstYear != st.FirstYear || c.LastYear != st.LastYear {
					t.Errorf("%s: %s 卡片 (卷数 %d 制作 %q 年份 %d–%d) 与维度统计 (%d %q %d–%d) / SQL 卷数 %d 不一致",
						name, c.Series, c.VolumeCount, c.Maker, c.FirstYear, c.LastYear, st.Count, st.Maker, st.FirstYear, st.LastYear, volumeCount[c.Series])
				}
				vols, n, err := repo.ListBySeries(ctx, c.Series, nil, 0, 100)
				if err != nil || int(n) != c.VolumeCount {
					t.Fatalf("%s: ListBySeries(%s) %d 卷 / %v", name, c.Series, n, err)
				}
				if c.FirstVolumeID != vols[0].ID {
					t.Errorf("%s: %s 第一卷 %d 与 by-facet 的第一卷 %d 不一致", name, c.Series, c.FirstVolumeID, vols[0].ID)
				}
				if !slices.Equal(c.CoverURLs, newestCovers[c.Series]) {
					t.Errorf("%s: %s 封面 %v 与 SQL 另排的最新三卷 %v 不一致", name, c.Series, c.CoverURLs, newestCovers[c.Series])
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: 合并顺序\n 实际 %v\n 期望 %v", name, got, want)
			}
			if all.SeriesTotal != wantSeries || all.SingleTotal != wantSingles {
				t.Errorf("%s: 系列 / 单卷应 %d / %d, 实际 %d / %d", name, wantSeries, wantSingles, all.SeriesTotal, all.SingleTotal)
			}
			if len(base.TagIDs) == 0 && !base.NoTags && len(base.Years) == 0 && !base.YearUnknown && len(base.Facets) == 0 &&
				(int64(all.SeriesTotal) != seriesSQL || int64(all.SingleTotal) != singlesSQL) {
				t.Errorf("%s: 不筛时系列 / 单卷应与 SQL 另算的 %d / %d 一致, 实际 %d / %d", name, seriesSQL, singlesSQL, all.SeriesTotal, all.SingleTotal)
			}

			// 一页 2 项翻到底
			var walked []string
			for page := 1; page <= 20; page++ {
				p, err := svc.ListSeriesByFilter(ctx, f, page, 2)
				if err != nil {
					t.Fatal(err)
				}
				if p.SeriesTotal != all.SeriesTotal || p.SingleTotal != all.SingleTotal {
					t.Fatalf("%s: 第 %d 页的总数与第一页不同", name, page)
				}
				for _, it := range p.Items {
					if it.Series != nil {
						walked = append(walked, "S:"+it.Series.Series)
					} else {
						walked = append(walked, fmt.Sprintf("#%d", it.Single.ID))
					}
				}
				if len(p.Items) < 2 {
					break
				}
			}
			distinct := slices.Compact(slices.Sorted(slices.Values(walked)))
			if !slices.Equal(walked, got) || len(distinct) != len(walked) || len(walked) != all.SeriesTotal+all.SingleTotal {
				t.Errorf("%s: 翻到底 %d 项 / 去重 %d / 总数 %d, 顺序 %v (一次取完 %v)", name, len(walked), len(distinct), all.SeriesTotal+all.SingleTotal, walked, got)
			}
		}
	}
}

// 本类做不到的条件 (评分排序、矛盾的组合) 与 ListByFilter 同样报 ErrFilterInvalid。
func TestDB_系列合并_条件不合法(t *testing.T) {
	_, _, svc := openSeriesFixture(t)
	for name, f := range map[string]shared.Filter{
		"评分排序":    {Sort: shared.SortRating},
		"缺排序":     {},
		"题材与没有题材": {Sort: shared.SortAdded, TagIDs: []int64{1}, NoTags: true},
	} {
		if _, err := svc.ListSeriesByFilter(context.Background(), f, 1, 20); !errors.Is(err, shared.ErrFilterInvalid) {
			t.Errorf("%s: 应 ErrFilterInvalid, 实际 %v", name, err)
		}
	}
}

// ⭐ 卷内顺序锁在 by-facet (ListBySeries) 上: 卷号正序 → 发行日正序 → id 正序, 无卷号 / 无发行日的排在同级最后。
// 乙验「卷号相同 (都没有) 时按发行日、不按 id」; 丙验「同卷号时无发行日的排后」; 甲验「无卷号的排最后」。
func TestDB_卷内顺序_ListBySeries(t *testing.T) {
	_, repo, _ := openSeriesFixture(t)
	for series, want := range map[string][]int64{
		"甲": {12, 11, 13},
		"乙": {22, 21},
		"丙": {32, 31, 33},
	} {
		items, _, err := repo.ListBySeries(context.Background(), series, nil, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, u := range items {
			got = append(got, u.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: 卷内顺序应 %v, 实际 %v", series, want, got)
		}
	}
}

// ⭐ 多个维度要【同一卷】同时满足: 戊的卷 61 只满足制作、卷 62 只满足品牌, 没有一卷两个都满足 ⇒ 戊不出现;
// 己的卷 71 两个都满足 ⇒ 己出现且命中 1 卷。
// 阳性对照: 两个条件单独用时戊都出现 —— 按「系列里各有一卷满足」合并的实现会让戊也出现。
func TestDB_系列合并_多个维度要同一卷满足(t *testing.T) {
	db := mediatest.OpenCleanTables(t, "ura_anime_tags", "ura_anime")
	for _, w := range []struct {
		id                   int64
		series, maker, label string
	}{
		{61, "戊", "MA", "LA"}, {62, "戊", "MB", "LB"},
		{71, "己", "MA", "LB"}, {72, "己", "MC", "LC"},
	} {
		if err := db.Table("ura_anime").Create(map[string]any{
			"id": w.id, "title_jp": fmt.Sprintf("s%03d", w.id), "cover_url": "/u/c.jpg", "media_folder": "/u/",
			"series": w.series, "maker": w.maker, "label": w.label,
			"created_at": fmt.Sprintf("2026-01-01 %02d:00:00", w.id%24),
		}).Error; err != nil {
			t.Fatalf("插入 %d 失败: %v", w.id, err)
		}
	}
	svc := NewService(NewRepository(db), shared.NewURLBuilder(seriesTestCDN))
	ctx := context.Background()
	maker := shared.FacetCond{Dim: shared.DimMaker, Value: "MA"}
	label := shared.FacetCond{Dim: shared.DimLabel, Value: "LB"}
	for _, c := range []struct {
		name   string
		facets []shared.FacetCond
		want   []string
	}{
		{"只按制作 (对照)", []shared.FacetCond{maker}, []string{"己×1", "戊×1"}},
		{"只按品牌 (对照)", []shared.FacetCond{label}, []string{"己×1", "戊×1"}},
		{"制作且品牌", []shared.FacetCond{maker, label}, []string{"己×1"}},
		{"品牌且制作 (先后不影响)", []shared.FacetCond{label, maker}, []string{"己×1"}},
	} {
		p, err := svc.ListSeriesByFilter(ctx, shared.Filter{Sort: shared.SortAdded, Facets: c.facets}, 1, 100)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := keysOf(p)
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: 应 %v, 实际 %v", c.name, c.want, got)
		}
	}
}
