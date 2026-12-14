package shared

import (
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
)

// ErrFacetOrderUnknown 不认识的顺序 (api 层映射成 InvalidArgument)。
var ErrFacetOrderUnknown = errors.New("不认识的维度取值顺序")

// FacetOrderFromProto 契约的顺序 → 本模块的顺序。未指定 = 部数 (加这个字段之前的调用方);
// 不认识的值报 ErrFacetOrderUnknown —— ⛔ 不当成部数, 那样调用方看不出顺序没生效。
func FacetOrderFromProto(o facetv1.FacetOrder) (FacetOrder, error) {
	switch o {
	case facetv1.FacetOrder_FACET_ORDER_UNSPECIFIED, facetv1.FacetOrder_FACET_ORDER_COUNT:
		return FacetOrderCount, nil
	case facetv1.FacetOrder_FACET_ORDER_LATEST:
		return FacetOrderLatest, nil
	}
	return 0, fmt.Errorf("%w: %d", ErrFacetOrderUnknown, o)
}

// OptTimestamp 日期 → 契约的 Timestamp; nil (没有这个日期) 原样给 nil (字段不给)。
func OptTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// DimFromProto 契约的维度 → 本模块的维度; 未指定返回 0 (各 service 视为不支持)。
func DimFromProto(d facetv1.Dim) FacetDim {
	switch d {
	case facetv1.Dim_DIM_ACTRESS:
		return DimActress
	case facetv1.Dim_DIM_ACTOR:
		return DimActor
	case facetv1.Dim_DIM_MAKER:
		return DimMaker
	case facetv1.Dim_DIM_STUDIO:
		return DimStudio
	case facetv1.Dim_DIM_SERIES:
		return DimSeries
	case facetv1.Dim_DIM_AUTHOR:
		return DimAuthor
	case facetv1.Dim_DIM_TAG:
		return DimTag
	case facetv1.Dim_DIM_DIRECTOR:
		return DimDirector
	case facetv1.Dim_DIM_COUNTRY:
		return DimCountry
	case facetv1.Dim_DIM_LABEL:
		return DimLabel
	}
	return 0
}

// FacetStatsToProto 统计结果 → 契约。
func FacetStatsToProto(stats []FacetStat) []*facetv1.FacetStat {
	out := make([]*facetv1.FacetStat, 0, len(stats))
	for _, s := range stats {
		out = append(out, &facetv1.FacetStat{
			Value:     s.Value,
			Count:     int32(s.Count),
			ImageUrl:  s.Image,
			ImageUrls: s.Images,
			Maker:     s.Maker,
			FirstYear: int32(s.FirstYear),
			LastYear:  int32(s.LastYear),
			LatestAt:  OptTimestamp(s.Latest),
		})
	}
	return out
}

// FacetSummaryToProto 说明 → 契约。
func FacetSummaryToProto(s FacetSummary) *facetv1.FacetSummary {
	return &facetv1.FacetSummary{
		Count:      int32(s.Count),
		FirstYear:  int32(s.FirstYear),
		LastYear:   int32(s.LastYear),
		TopMakers:  nameCountsToProto(s.TopMakers),
		CoStars:    nameCountsToProto(s.CoStars),
		Tags:       tagIDCountsToProto(s.Tags),
		KindCounts: nameCountsToProto(s.KindCounts),
	}
}

// YearCountsToProto 各年份作品数 → 契约。
func YearCountsToProto(items []YearCount) []*facetv1.YearCount {
	out := make([]*facetv1.YearCount, 0, len(items))
	for _, y := range items {
		out = append(out, &facetv1.YearCount{Year: int32(y.Year), Count: int32(y.Count)})
	}
	return out
}

func nameCountsToProto(items []NameCount) []*facetv1.NameCount {
	out := make([]*facetv1.NameCount, 0, len(items))
	for _, n := range items {
		out = append(out, &facetv1.NameCount{Name: n.Name, Count: int32(n.Count)})
	}
	return out
}

func tagIDCountsToProto(items []TagCount) []*facetv1.TagIdCount {
	out := make([]*facetv1.TagIdCount, 0, len(items))
	for _, t := range items {
		out = append(out, &facetv1.TagIdCount{TagId: t.TagID, Count: int32(t.Count)})
	}
	return out
}
