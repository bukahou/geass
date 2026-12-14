package voice

import (
	"context"
	"reflect"
	"testing"

	"github.com/bukahou/geass/internal/media/shared"
)

// 落库测试: 计数按类型拆开 (出品方 / 季 / 没有出品方、作者的维度说明、作品页「其它音声」)。
// 期望值按下面这份数据手数 (⛔ 不照被测代码的口径推)。
//
//	步非烟 第 2 季: 201 / 202 音声 (系列 A 的上下), 203 喊麦   → 音声 2、喊麦 1
//	步非烟 第 3 季: 204 喊麦                                      → 喊麦 1
//	步非烟 没有季: 205 音声                                       → 音声 1  (步非烟合计: 音声 3、喊麦 2)
//	小苮儿 没有季: 206 / 207 喊麦                                 → 只有喊麦 2 (单库)
//	没有出品方:    208 音声、209 / 210 喊麦                       → 音声 1、喊麦 2
//	作者: 千媚 = 203 / 208 / 209 / 210 (跨库: 音声 1、喊麦 3); 小烟 = 201 / 202 / 210 (跨库: 音声 2、喊麦 1);
//	      阿木 = 206 / 207 (只有喊麦); 小琳 = 205 (只有音声)
var countPartsFixture = []voiceRow{
	{id: 201, studio: "步非烟", season: 2, series: "A", ep: 1, author: "小烟"},
	{id: 202, studio: "步非烟", season: 2, series: "A", ep: 2, author: "小烟"},
	{id: 203, studio: "步非烟", season: 2, author: "千媚", typ: "hanmai"},
	{id: 204, studio: "步非烟", season: 3, author: "某人", typ: "hanmai"},
	{id: 205, studio: "步非烟", author: "小琳"},
	{id: 206, studio: "小苮儿", author: "阿木", typ: "hanmai"},
	{id: 207, studio: "小苮儿", author: "阿木", typ: "hanmai"},
	{id: 208, author: "千媚"},
	{id: 209, author: "千媚", typ: "hanmai"},
	{id: 210, author: "千媚、小烟", typ: "hanmai"},
}

func TestDB_出品方清单_按类型拆开(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, countPartsFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	got, err := svc.ListStudios(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := StudioList{
		Items: []StudioStat{
			{Studio: "步非烟", WorkCount: 5, WorkCounts: TypeCounts{"audio_drama": 3, "hanmai": 2}, SeriesCount: 1, Seasons: []SeasonStat{
				{Season: 2, WorkCount: 3, WorkCounts: TypeCounts{"audio_drama": 2, "hanmai": 1}, SeriesCount: 1},
				{Season: 3, WorkCount: 1, WorkCounts: TypeCounts{"hanmai": 1}},
			}},
			{Studio: "小苮儿", WorkCount: 2, WorkCounts: TypeCounts{"hanmai": 2}},
		},
		NoStudioWorks: 3, NoStudioWorkCounts: TypeCounts{"audio_drama": 1, "hanmai": 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("出品方清单不符\ngot  %+v\nwant %+v", got, want)
	}
}

// 维度说明的 count 与 by-facet (ListByAuthor) 的总数相同, 按类型拆开的各项之和 = count。
func TestDB_作者说明_按类型拆开且之和等于列表总数(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, countPartsFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()
	for _, c := range []struct {
		author string
		want   []shared.NameCount
	}{
		{"千媚", []shared.NameCount{{Name: "audio_drama", Count: 1}, {Name: "hanmai", Count: 3}}},
		{"小烟", []shared.NameCount{{Name: "audio_drama", Count: 2}, {Name: "hanmai", Count: 1}}},
		{"阿木", []shared.NameCount{{Name: "hanmai", Count: 2}}},
		{"小琳", []shared.NameCount{{Name: "audio_drama", Count: 1}}},
	} {
		s, err := svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimAuthor, Value: c.author})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(s.KindCounts, c.want) {
			t.Errorf("%s: 按类型拆开应 %v, 实际 %v", c.author, c.want, s.KindCounts)
		}
		sum := 0
		for _, k := range s.KindCounts {
			sum += k.Count
		}
		p, err := svc.ListByAuthor(ctx, c.author, nil, 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		if sum != s.Count || int64(s.Count) != p.Total {
			t.Errorf("%s: 拆开之和 %d / count %d / 列表总数 %d 应相同", c.author, sum, s.Count, p.Total)
		}
	}
	// 题材 / 系列维度同一份: 系列 A 只有音声
	s, err := svc.GetFacetSummary(ctx, shared.SummaryQuery{Dim: shared.DimSeries, Value: "A"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.KindCounts, []shared.NameCount{{Name: "audio_drama", Count: 2}}) || s.Count != 2 {
		t.Errorf("系列 A: 应只有音声 2, 实际 count=%d %v", s.Count, s.KindCounts)
	}
}

// 「其它音声」的总数按类型拆开: 209 (千媚, 单篇) 的其它 = 203 / 208 / 210; 201 (小烟, 系列 A) 去掉本集与系列 A 后只剩 210。
func TestDB_其它音声_总数按类型拆开(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, countPartsFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()
	for _, c := range []struct {
		id    int64
		ids   []int64
		count TypeCounts
	}{
		{209, []int64{203, 208, 210}, TypeCounts{"audio_drama": 1, "hanmai": 2}},
		{201, []int64{210}, TypeCounts{"hanmai": 1}},
	} {
		p, err := svc.ListAuthorOthers(ctx, c.id, 1, 100)
		if got := pageIDs(t, p, err); !reflect.DeepEqual(got, c.ids) {
			t.Errorf("%d 的其它音声应 %v, 实际 %v", c.id, c.ids, got)
		}
		if !reflect.DeepEqual(p.TotalCounts, c.count) || int64(p.TotalCounts.total()) != p.Total {
			t.Errorf("%d: 按类型拆开应 %v (之和 = 总数), 实际 %v / 总数 %d", c.id, c.count, p.TotalCounts, p.Total)
		}
	}
}
