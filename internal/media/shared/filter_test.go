package shared

import (
	"context"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
)

// 组合筛选的条件判断: 做不到的一律报错 (映射成 InvalidArgument), ⛔ 不静默取一边、不当作没给。
func TestFilterValidate(t *testing.T) {
	cols := map[FacetDim]DimColumn{DimMaker: {Column: "maker", Match: MatchContains}, DimSeries: {Column: "series", Match: MatchContains}}
	one := func(d FacetDim, v string) []FacetCond { return []FacetCond{{Dim: d, Value: v}} }
	noRating := FilterSource{Table: "av", TagTable: "av_tags", TagFK: "av_id"}
	withRating := FilterSource{Table: "movie", TagTable: "movie_tags", TagFK: "movie_id", Rating: true}
	withCompletion := FilterSource{Table: "drama", TagTable: "drama_tags", TagFK: "drama_id", Rating: true, Completion: true}
	bad := []struct {
		name string
		src  FilterSource
		f    Filter
		want error
	}{
		{"缺排序", noRating, Filter{}, ErrFilterInvalid},
		{"没有评分列按评分排", noRating, Filter{Sort: SortRating}, ErrFilterInvalid},
		{"题材与没有题材同给", noRating, Filter{Sort: SortAdded, TagIDs: []int64{1}, NoTags: true}, ErrFilterInvalid},
		{"年份与年份未知同给", noRating, Filter{Sort: SortAdded, Years: []int{2024}, YearUnknown: true}, ErrFilterInvalid},
		{"本类没有的维度", noRating, Filter{Sort: SortAdded, Facets: one(DimActress, "x")}, ErrDimUnsupported},
		{"题材当维度", noRating, Filter{Sort: SortAdded, Facets: one(DimTag, "1")}, ErrFilterInvalid},
		{"维度值为空", noRating, Filter{Sort: SortAdded, Facets: one(DimMaker, "")}, ErrFilterInvalid},
		{"缺维度", noRating, Filter{Sort: SortAdded, Facets: one(0, "x")}, ErrFilterInvalid},
		{"同一维度两次", noRating, Filter{Sort: SortAdded, Facets: []FacetCond{{Dim: DimMaker, Value: "S1"}, {Dim: DimSeries, Value: "A"}, {Dim: DimMaker, Value: "S2"}}}, ErrFilterInvalid},
		{"第二个维度本类没有", noRating, Filter{Sort: SortAdded, Facets: []FacetCond{{Dim: DimMaker, Value: "S1"}, {Dim: DimActress, Value: "x"}}}, ErrDimUnsupported},
		{"契约里有认不出的字段", noRating, Filter{Sort: SortAdded, unknownFields: true}, ErrFilterInvalid},
		{"没有完结状态列按完结筛", noRating, Filter{Sort: SortAdded, Completed: ptrBool(true)}, ErrFilterInvalid},
		{"没有完结状态列按连载筛", withRating, Filter{Sort: SortAdded, Completed: ptrBool(false)}, ErrFilterInvalid},
	}
	for _, c := range bad {
		err := c.src.Validate(cols, c.f)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: 应报 %v, 实际 %v", c.name, c.want, err)
		}
		if ce := new(connect.Error); !errors.As(FilterRPCError(context.Background(), err, func(_ context.Context, e error) error { return e }), &ce) || ce.Code() != connect.CodeInvalidArgument {
			t.Errorf("%s: 应映射成 InvalidArgument, 实际 %v", c.name, FilterRPCError(context.Background(), err, func(_ context.Context, e error) error { return e }))
		}
	}
	good := []struct {
		src FilterSource
		f   Filter
	}{
		{noRating, Filter{Sort: SortAdded}},
		{noRating, Filter{Sort: SortReleased, TagIDs: []int64{1, 2}, Years: []int{2023, 2024}, Facets: one(DimMaker, "S1")}},
		{noRating, Filter{Sort: SortAdded, Facets: []FacetCond{{Dim: DimMaker, Value: "S1"}, {Dim: DimSeries, Value: "A"}}}},
		{noRating, Filter{Sort: SortAdded, NoTags: true, YearUnknown: true}},
		{withRating, Filter{Sort: SortRating}},
		{withCompletion, Filter{Sort: SortAdded, Completed: ptrBool(false)}},
	}
	for _, c := range good {
		if err := c.src.Validate(cols, c.f); err != nil {
			t.Errorf("%+v 应通过, 实际 %v", c.f, err)
		}
	}
}

// 契约的排序一一翻译; 未指定的留 0 (由 Validate 判为缺少排序)。维度条件逐个翻译, 顺序不变。
func TestFilterFromProto(t *testing.T) {
	f := FilterFromProto(&facetv1.Filter{Sort: facetv1.Sort_SORT_RATING_DESC, TagIds: []int64{3}, Years: []int32{1999},
		Facets: []*facetv1.FacetCondition{{Dim: facetv1.Dim_DIM_LABEL, Value: "v"}, {Dim: facetv1.Dim_DIM_MAKER, Value: "m"}}})
	if f.Sort != SortRating || len(f.TagIDs) != 1 || f.Years[0] != 1999 ||
		!slices.Equal(f.Facets, []FacetCond{{Dim: DimLabel, Value: "v"}, {Dim: DimMaker, Value: "m"}}) || f.unknownFields {
		t.Fatalf("翻译不对: %+v", f)
	}
	for s, want := range map[facetv1.Sort]FilterSort{
		facetv1.Sort_SORT_UNSPECIFIED: 0, facetv1.Sort_SORT_ADDED_DESC: SortAdded,
		facetv1.Sort_SORT_RELEASE_DESC: SortReleased, facetv1.Sort_SORT_RATING_DESC: SortRating,
	} {
		if got := FilterFromProto(&facetv1.Filter{Sort: s}).Sort; got != want {
			t.Errorf("%v → %v, 应 %v", s, got, want)
		}
	}
}

func ptrBool(b bool) *bool { return &b }

// 调用方按旧契约发来单个维度值 (已停用的 6 / 7 号字段): 本服务认不出 ⇒ 判为不合法, ⛔ 不当成「不按维度筛」。
// 阳性对照: 同一条件不带旧字段时通过。
func TestFilterFromProto_认不出的字段不合法(t *testing.T) {
	src := FilterSource{Table: "av", TagTable: "av_tags", TagFK: "av_id"}
	cols := map[FacetDim]DimColumn{DimMaker: {Column: "maker", Match: MatchContains}}
	clean := &facetv1.Filter{Sort: facetv1.Sort_SORT_ADDED_DESC}
	if err := src.Validate(cols, FilterFromProto(clean)); err != nil {
		t.Fatalf("对照: 不带旧字段应通过, 实际 %v", err)
	}
	b, err := proto.Marshal(clean)
	if err != nil {
		t.Fatal(err)
	}
	// 旧写法: dim = 6 (varint 3 = DIM_MAKER), value = 7 (字符串)
	b = protowire.AppendTag(b, 6, protowire.VarintType)
	b = protowire.AppendVarint(b, 3)
	b = protowire.AppendTag(b, 7, protowire.BytesType)
	b = protowire.AppendString(b, "S1")
	legacy := &facetv1.Filter{}
	if err := proto.Unmarshal(b, legacy); err != nil {
		t.Fatal(err)
	}
	if err := src.Validate(cols, FilterFromProto(legacy)); !errors.Is(err, ErrFilterInvalid) {
		t.Fatalf("带旧字段应判为不合法, 实际 %v", err)
	}
	// 维度条件里认不出的字段同理
	cond := &facetv1.FacetCondition{Dim: facetv1.Dim_DIM_MAKER, Value: "S1"}
	cond.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 9, protowire.VarintType), 1))
	withCond := &facetv1.Filter{Sort: facetv1.Sort_SORT_ADDED_DESC, Facets: []*facetv1.FacetCondition{cond}}
	if err := src.Validate(cols, FilterFromProto(withCond)); !errors.Is(err, ErrFilterInvalid) {
		t.Fatalf("维度条件里带认不出的字段应判为不合法, 实际 %v", err)
	}
}

// 完结状态是 optional: 没设 = 不加条件 (nil), 设了 false = 只要连载中 —— 两者不能混。
func TestFilterFromProto_完结状态(t *testing.T) {
	if f := FilterFromProto(&facetv1.Filter{}); f.Completed != nil {
		t.Errorf("没设完结状态应为 nil, 实际 %v", *f.Completed)
	}
	f := FilterFromProto(&facetv1.Filter{IsCompleted: ptrBool(false)})
	if f.Completed == nil || *f.Completed {
		t.Errorf("设了 false 应为 &false, 实际 %v", f.Completed)
	}
}

// 完结 / 连载的部数只在有完结状态的表上给; 没有时 proto 里不设 (⛔ 不是 0)。
func TestFilterCountsToProto_完结状态(t *testing.T) {
	if p := FilterCountsToProto(FilterCounts{}); p.CompletedCount != nil || p.OngoingCount != nil {
		t.Errorf("没有完结状态时不应设部数: %v", p)
	}
	p := FilterCountsToProto(FilterCounts{Completion: &CompletionCounts{Completed: 3, Ongoing: 0}})
	if p.CompletedCount == nil || p.GetCompletedCount() != 3 || p.OngoingCount == nil || p.GetOngoingCount() != 0 {
		t.Errorf("部数不对: %v", p)
	}
}
