package browse

import (
	"reflect"
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

func tc(mt api.MediaType, n int) api.TypeCount { return api.TypeCount{MediaType: mt, Count: n} }

// 私密那张 (没有 since): 从最早有作品的年份逐年画, 年份连续 (空年份各项为 0), counts 按 av → uraanime → threed, total 是各项之和。
func Test年份柱图_无since逐年且顺序固定(t *testing.T) {
	got := privateYearChart.build(map[api.MediaType][]releaseYearCount{
		api.MediaTypeAv:       {{Year: 2019, Count: 2}, {Year: 2021, Count: 5}},
		api.MediaTypeUraanime: {},
		api.MediaTypeThreed:   {{Year: 2021, Count: 1}},
	})
	av, ura, d3 := api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed
	want := &api.YearChart{
		MediaTypes: []api.MediaType{av, ura, d3},
		Columns: []api.YearStack{
			{Year: 2019, Total: 2, Counts: []api.TypeCount{tc(av, 2), tc(ura, 0), tc(d3, 0)}},
			{Year: 2020, Total: 0, Counts: []api.TypeCount{tc(av, 0), tc(ura, 0), tc(d3, 0)}},
			{Year: 2021, Total: 6, Counts: []api.TypeCount{tc(av, 5), tc(ura, 0), tc(d3, 1)}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("柱图不符\ngot  %+v\nwant %+v", got, want)
	}
}

// 公开那张 (since 2000): 更早的作品并成第一柱 (earlier, year = 1999), 逐年从 2000 (含) 画到最晚那年 (中间没有作品的年份也给)。
func Test年份柱图_since合并更早的年份(t *testing.T) {
	got := publicYearChart.build(map[api.MediaType][]releaseYearCount{
		api.MediaTypeAnime: {{Year: 1998, Count: 1}, {Year: 2000, Count: 2}, {Year: 2002, Count: 3}},
		api.MediaTypeMovie: {{Year: 1972, Count: 2}, {Year: 2001, Count: 4}},
	})
	an, mv := api.MediaTypeAnime, api.MediaTypeMovie
	earlier, since := true, 2000
	want := &api.YearChart{
		MediaTypes: []api.MediaType{an, mv},
		Since:      &since,
		Columns: []api.YearStack{
			{Year: 1999, Earlier: &earlier, Total: 3, Counts: []api.TypeCount{tc(an, 1), tc(mv, 2)}},
			{Year: 2000, Total: 2, Counts: []api.TypeCount{tc(an, 2), tc(mv, 0)}}, // since 当年不并进合并柱
			{Year: 2001, Total: 4, Counts: []api.TypeCount{tc(an, 0), tc(mv, 4)}},
			{Year: 2002, Total: 3, Counts: []api.TypeCount{tc(an, 3), tc(mv, 0)}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("柱图不符\ngot  %+v\nwant %+v", got, want)
	}
	// 没有更早的作品: 没有合并柱, 但仍从 since 画起 (2000、2001 是空柱)
	got = publicYearChart.build(map[api.MediaType][]releaseYearCount{
		api.MediaTypeAnime: {{Year: 2002, Count: 1}},
		api.MediaTypeMovie: {},
	})
	if got == nil || len(got.Columns) != 3 || got.Columns[0].Year != 2000 || got.Columns[0].Earlier != nil {
		t.Fatalf("没有更早的作品时应从 2000 起逐年、没有合并柱, 实际 %+v", got)
	}
}

// 某一类没取到 → 整张省略 (⛔ 不把它画成 0); 都没有作品 → 省略。
func Test年份柱图_缺一类或没有作品时省略(t *testing.T) {
	if c := publicYearChart.build(map[api.MediaType][]releaseYearCount{api.MediaTypeAnime: {{Year: 2010, Count: 1}}}); c != nil {
		t.Fatalf("movie 没取到应整张省略, 实际 %+v", c)
	}
	if c := privateYearChart.build(map[api.MediaType][]releaseYearCount{api.MediaTypeAv: {}, api.MediaTypeUraanime: {}, api.MediaTypeThreed: {}}); c != nil {
		t.Fatalf("三类都没有作品应省略, 实际 %+v", c)
	}
	if c := privateYearChart.build(nil); c != nil {
		t.Fatalf("没有数据应省略, 实际 %+v", c)
	}
}

// ⭐ 私密那张只给有 content:adult 的调用者: 即使私密的数已经在手里, 无权也不给; 公开那张对谁都给。
func Test片库年份柱图_私密只给有权限的人(t *testing.T) {
	pub := map[api.MediaType][]releaseYearCount{api.MediaTypeAnime: {{Year: 2010, Count: 1}}, api.MediaTypeMovie: {}}
	priv := map[api.MediaType][]releaseYearCount{api.MediaTypeAv: {{Year: 2020, Count: 3}}, api.MediaTypeUraanime: {}, api.MediaTypeThreed: {}}
	p, s := libraryYearCharts(false, pub, priv)
	if p == nil || s != nil {
		t.Fatalf("无权限: 应只有公开那张, 实际 public=%v private=%v", p, s)
	}
	p, s = libraryYearCharts(true, pub, priv)
	if p == nil || s == nil || s.Columns[0].Counts[0] != tc(api.MediaTypeAv, 3) {
		t.Fatalf("有权限: 两张都应有, 实际 public=%v private=%v", p, s)
	}
}

// 两张图的类型都必须是 /years 支持的 (fetchYearCounts 的静态路由表), 否则那类永远取不到、整张永远省略。
func Test年份柱图_类型都能按年份统计(t *testing.T) {
	h := &Handler{}
	for _, sp := range []yearChartSpec{publicYearChart, privateYearChart} {
		for _, mt := range sp.types {
			func() {
				defer func() { _ = recover() }() // 支持的类型会去打下游 (media 为 nil → panic), 说明路由表认它
				if _, err := h.fetchYearCounts(t.Context(), mt); err != nil {
					t.Errorf("%s 不在 /years 的路由表里: %v", mt, err)
				}
			}()
		}
	}
}
