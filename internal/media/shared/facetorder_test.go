package shared

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	"github.com/bukahou/geass/internal/namelist"
)

// day 某一天 (JST 当天 00:00, 与连接串 loc=Asia/Tokyo 读出的 DATE 同一种值)。
func day(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.FixedZone("JST", 9*3600))
	return &t
}

func valuesOf(stats []FacetStat) []string {
	out := make([]string, 0, len(stats))
	for _, s := range stats {
		out = append(out, s.Value)
	}
	return out
}

// 多值列拆开后每个取值各自取「自己那批作品里最晚的日期」—— 与计数同一批作品:
// 合演那部算进两人, 只写了一人的那部只算一人; 没有日期的作品照常计数、不影响日期。
func Test最新日期与计数同一批作品(t *testing.T) {
	col := DimColumn{Column: "author", Match: MatchSepList, Sep: namelist.IdeographicComma, Person: true}
	works := []FacetWork{
		{ID: 1, Raw: "小烟、小琳", Latest: day(2026, 11, 27)},
		{ID: 2, Raw: "小烟", Latest: day(2026, 12, 1)},
		{ID: 3, Raw: "小琳", Latest: nil},
		{ID: 4, Raw: "小琳、小琳", Latest: day(2025, 1, 2)}, // 同一部里写两次只算一次
		{ID: 5, Raw: "小烟儿", Latest: day(2026, 12, 5)},  // 名字是「小烟」的前缀扩展, 不算进小烟
		{ID: 6, Raw: "无日期", Latest: nil},
	}
	got := map[string]FacetStat{}
	for _, s := range AggregateFacetStats(works, col, false, "", 0, FacetOrderCount) {
		got[s.Value] = s
	}
	check := func(v string, count int, latest *time.Time) {
		t.Helper()
		s, ok := got[v]
		if !ok {
			t.Fatalf("缺取值 %q", v)
		}
		if s.Count != count {
			t.Errorf("%q 部数 %d, 应 %d", v, s.Count, count)
		}
		switch {
		case latest == nil && s.Latest != nil:
			t.Errorf("%q 不该有日期, 实际 %v", v, s.Latest)
		case latest != nil && (s.Latest == nil || !s.Latest.Equal(*latest)):
			t.Errorf("%q 最新日期 %v, 应 %v", v, s.Latest, latest)
		}
	}
	check("小烟", 2, day(2026, 12, 1))
	check("小琳", 3, day(2026, 11, 27))
	check("小烟儿", 1, day(2026, 12, 5))
	check("无日期", 1, nil)
}

// 最近更新的全序: 日期新到旧 → 同日部数多到少 → 同数名字升序; 一部有日期的都没有的排最后 (它们之间也按部数、名字)。
func Test最近更新的顺序与平局(t *testing.T) {
	col := DimColumn{Column: "series", Match: MatchExact}
	works := []FacetWork{
		{ID: 1, Raw: "B", Latest: day(2026, 11, 27)},
		{ID: 2, Raw: "A", Latest: day(2026, 11, 27)},
		{ID: 3, Raw: "A", Latest: day(2020, 1, 1)},   // A 与 B 同日, A 两部排前
		{ID: 4, Raw: "C", Latest: day(2026, 11, 27)}, // C 与 B 同日同数, 按名字
		{ID: 5, Raw: "D", Latest: day(2026, 12, 1)},  // 最新
		{ID: 6, Raw: "E", Latest: day(2001, 1, 1)},
		{ID: 7, Raw: "N2"}, {ID: 8, Raw: "N2"}, // 没有日期, 两部
		{ID: 9, Raw: "N1"}, // 没有日期, 一部
		{ID: 10, Raw: "N0"},
		{ID: 11, Raw: "E"}, {ID: 12, Raw: "E"}, {ID: 13, Raw: "E"}, // E 部数最多, 但日期最旧
	}
	latest := valuesOf(AggregateFacetStats(works, col, false, "", 0, FacetOrderLatest))
	if want := []string{"D", "A", "B", "C", "E", "N2", "N0", "N1"}; !reflect.DeepEqual(latest, want) {
		t.Fatalf("最近更新顺序\n实际 %v\n应为 %v", latest, want)
	}
	// 默认顺序不看日期 (count DESC, value ASC), 与加日期之前一样。
	count := valuesOf(AggregateFacetStats(works, col, false, "", 0, FacetOrderCount))
	if want := []string{"E", "A", "N2", "B", "C", "D", "N0", "N1"}; !reflect.DeepEqual(count, want) {
		t.Fatalf("部数顺序\n实际 %v\n应为 %v", count, want)
	}
	// limit 截在排序之后; keyword 先过滤再排。
	if got := valuesOf(AggregateFacetStats(works, col, false, "", 3, FacetOrderLatest)); !reflect.DeepEqual(got, []string{"D", "A", "B"}) {
		t.Fatalf("limit=3 应取最近更新的前 3 个, 实际 %v", got)
	}
	if got := valuesOf(AggregateFacetStats(works, col, false, "n", 0, FacetOrderLatest)); !reflect.DeepEqual(got, []string{"N2", "N0", "N1"}) {
		t.Fatalf("keyword=n 应只留 N*, 顺序同上, 实际 %v", got)
	}
}

// 同一天不同时刻的两个值按日比较 (同日 → 看部数), 不按时刻 —— 客户端只显示日期, 按时刻排会看起来是乱的。
// 入参已经是 DATE() 之后的值; 这里用两个「同一天」的值验证比较的是相等而不是先后。
func Test最近更新_同一天算平局(t *testing.T) {
	col := DimColumn{Column: "series", Match: MatchExact}
	works := []FacetWork{
		{ID: 1, Raw: "Z", Latest: day(2026, 11, 27)},
		{ID: 2, Raw: "Y", Latest: day(2026, 11, 27)},
		{ID: 3, Raw: "Y", Latest: day(2026, 11, 27)},
	}
	if got := valuesOf(AggregateFacetStats(works, col, false, "", 0, FacetOrderLatest)); !reflect.DeepEqual(got, []string{"Y", "Z"}) {
		t.Fatalf("同日应按部数, 实际 %v", got)
	}
}

func Test顺序的契约翻译(t *testing.T) {
	for in, want := range map[facetv1.FacetOrder]FacetOrder{
		facetv1.FacetOrder_FACET_ORDER_UNSPECIFIED: FacetOrderCount,
		facetv1.FacetOrder_FACET_ORDER_COUNT:       FacetOrderCount,
		facetv1.FacetOrder_FACET_ORDER_LATEST:      FacetOrderLatest,
	} {
		got, err := FacetOrderFromProto(in)
		if err != nil || got != want {
			t.Errorf("%v → %v, %v; 应 %v", in, got, err, want)
		}
	}
	if _, err := FacetOrderFromProto(facetv1.FacetOrder(99)); !errors.Is(err, ErrFacetOrderUnknown) {
		t.Fatalf("不认识的顺序应报 ErrFacetOrderUnknown, 实际 %v", err)
	}
	if got := FacetRPCError(context.Background(), ErrFacetOrderUnknown, func(context.Context, error) error { return nil }); got == nil {
		t.Fatal("不认识的顺序应映射成 InvalidArgument, 不是交给 internal")
	}
}

func Test最新日期进契约(t *testing.T) {
	out := FacetStatsToProto([]FacetStat{{Value: "a", Count: 1, Latest: day(2026, 11, 27)}, {Value: "b", Count: 1}})
	if got := out[0].GetLatestAt().AsTime(); !got.Equal(*day(2026, 11, 27)) {
		t.Fatalf("latest_at 应是 2026-11-27 JST 00:00, 实际 %v", got)
	}
	if out[1].GetLatestAt() != nil {
		t.Fatal("没有日期时不给 latest_at")
	}
}
