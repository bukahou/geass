package shared

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/bukahou/geass/internal/namelist"
)

// fakeSummaryReader 记下说明取了哪组作品、标签统计排除了哪些。
type fakeSummaryReader struct {
	works       []SummaryWork
	byTagsGot   []int64
	byValueGot  string
	excludeGot  []int64
	tagIDsGotOf []int64
}

func (f *fakeSummaryReader) ListSummaryWorks(_ context.Context, _ FacetDim, value string) ([]SummaryWork, error) {
	f.byValueGot = value
	return f.works, nil
}

func (f *fakeSummaryReader) ListSummaryWorksByTags(_ context.Context, tagIDs []int64) ([]SummaryWork, error) {
	f.byTagsGot = tagIDs
	return f.works, nil
}

func (f *fakeSummaryReader) TagCountsOfIDs(_ context.Context, ids, exclude []int64, _ int) ([]TagCount, error) {
	f.tagIDsGotOf, f.excludeGot = ids, exclude
	return []TagCount{{TagID: 9, Count: 2}}, nil
}

// 题材维度: 作品集合按标签取 (不查列); 给常在的厂牌、不给一起出演; 标签统计排除维度本身的标签。
func TestFacetSummaryOf_题材维度(t *testing.T) {
	r := &fakeSummaryReader{works: []SummaryWork{
		{ID: 1, Year: 2020, Maker: "S1", Cast: "A, B"},
		{ID: 2, Year: 2022, Maker: "S1", Cast: "A"},
	}}
	got, err := FacetSummaryOf(context.Background(), r, map[FacetDim]DimColumn{DimActress: actressCol},
		SummaryQuery{Dim: DimTag, TagIDs: []int64{3, 5}}, namelist.Comma)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.byTagsGot, []int64{3, 5}) || r.byValueGot != "" {
		t.Fatalf("应按标签 [3 5] 取作品、不查列, 实际 byTags=%v byValue=%q", r.byTagsGot, r.byValueGot)
	}
	if !reflect.DeepEqual(r.excludeGot, []int64{3, 5}) || !reflect.DeepEqual(r.tagIDsGotOf, []int64{1, 2}) {
		t.Fatalf("标签统计应针对作品 [1 2] 且排除 [3 5], 实际 ids=%v exclude=%v", r.tagIDsGotOf, r.excludeGot)
	}
	want := FacetSummary{Count: 2, FirstYear: 2020, LastYear: 2022, TopMakers: []NameCount{{"S1", 2}}, CoStars: []NameCount{}, Tags: []TagCount{{TagID: 9, Count: 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("说明不符\ngot  %+v\nwant %+v", got, want)
	}
}

// 题材维度不带标签 id → ErrTagIDsRequired (api 层 400); 列维度照旧查列、不排除标签 (阳性对照)。
func TestFacetSummaryOf_题材维度要有标签且列维度不排除(t *testing.T) {
	r := &fakeSummaryReader{works: []SummaryWork{{ID: 7, Cast: "A, B"}}}
	cols := map[FacetDim]DimColumn{DimActress: actressCol}
	if _, err := FacetSummaryOf(context.Background(), r, cols, SummaryQuery{Dim: DimTag}, namelist.Comma); !errors.Is(err, ErrTagIDsRequired) {
		t.Fatalf("没带标签 id 应 ErrTagIDsRequired, 实际 %v", err)
	}
	got, err := FacetSummaryOf(context.Background(), r, cols, SummaryQuery{Dim: DimActress, Value: "A"}, namelist.Comma)
	if err != nil {
		t.Fatal(err)
	}
	if r.byValueGot != "A" || r.excludeGot != nil || len(got.CoStars) != 1 || got.CoStars[0].Name != "B" {
		t.Fatalf("列维度应按取值查、不排除标签、给一起出演, 实际 value=%q exclude=%v coStars=%v", r.byValueGot, r.excludeGot, got.CoStars)
	}
	if _, err := FacetSummaryOf(context.Background(), r, cols, SummaryQuery{Dim: DimSeries, Value: "x"}, namelist.Comma); !errors.Is(err, ErrDimUnsupported) {
		t.Fatalf("表外的列维度应 ErrDimUnsupported, 实际 %v", err)
	}
}
