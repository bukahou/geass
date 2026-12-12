package shared

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
)

// 组合筛选的条件判断: 做不到的一律报错 (映射成 InvalidArgument), ⛔ 不静默取一边、不当作没给。
func TestFilterValidate(t *testing.T) {
	cols := map[FacetDim]DimColumn{DimMaker: {Column: "maker", Match: MatchContains}}
	noRating := FilterSource{Table: "av", TagTable: "av_tags", TagFK: "av_id"}
	withRating := FilterSource{Table: "movie", TagTable: "movie_tags", TagFK: "movie_id", Rating: true}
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
		{"本类没有的维度", noRating, Filter{Sort: SortAdded, Dim: DimActress, Value: "x"}, ErrDimUnsupported},
		{"题材当维度", noRating, Filter{Sort: SortAdded, Dim: DimTag, Value: "1"}, ErrFilterInvalid},
		{"维度值为空", noRating, Filter{Sort: SortAdded, Dim: DimMaker}, ErrFilterInvalid},
	}
	for _, c := range bad {
		err := c.src.Validate(cols, c.f)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: 应报 %v, 实际 %v", c.name, c.want, err)
		}
		if ce := new(connect.Error); !errors.As(FilterRPCError(err, func(e error) error { return e }), &ce) || ce.Code() != connect.CodeInvalidArgument {
			t.Errorf("%s: 应映射成 InvalidArgument, 实际 %v", c.name, FilterRPCError(err, func(e error) error { return e }))
		}
	}
	good := []struct {
		src FilterSource
		f   Filter
	}{
		{noRating, Filter{Sort: SortAdded}},
		{noRating, Filter{Sort: SortReleased, TagIDs: []int64{1, 2}, Years: []int{2023, 2024}, Dim: DimMaker, Value: "S1"}},
		{noRating, Filter{Sort: SortAdded, NoTags: true, YearUnknown: true}},
		{withRating, Filter{Sort: SortRating}},
	}
	for _, c := range good {
		if err := c.src.Validate(cols, c.f); err != nil {
			t.Errorf("%+v 应通过, 实际 %v", c.f, err)
		}
	}
}

// 契约的排序一一翻译; 未指定的留 0 (由 Validate 判为缺少排序)。
func TestFilterFromProto(t *testing.T) {
	f := FilterFromProto(&facetv1.Filter{Sort: facetv1.Sort_SORT_RATING_DESC, TagIds: []int64{3}, Years: []int32{1999}, Dim: facetv1.Dim_DIM_LABEL, Value: "v"})
	if f.Sort != SortRating || len(f.TagIDs) != 1 || f.Years[0] != 1999 || f.Dim != DimLabel || f.Value != "v" {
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
