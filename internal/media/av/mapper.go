package av

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// mapper.go: GORM model ↔ proto message 双向转换。
// 跟 anime/drama 比, 转换更简单 (无 Episode 数组)。

// ============ Model → Proto ============

func avToProto(a *AV) *avv1.AV {
	if a == nil {
		return nil
	}
	return &avv1.AV{
		Id:          a.ID,
		Code:        a.Code,
		Title:       a.Title,
		Actress:     a.Actress,
		Maker:       a.Maker,
		ReleaseDate: timestampOrNil(a.ReleaseDate),
		Duration:    a.Duration,
		CoverUrl:    a.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 9, 10);
		// dmmCID / stillsCount 同理是内部细节, 不出契约。
		ViewCount:     a.ViewCount,
		FavoriteCount: a.FavoriteCount,
		CreatedAt:     timestampOrNil(shared.DatetimeUTC(a.CreatedAt)),
		UpdatedAt:     timestampOrNil(a.UpdatedAt),
		TitleEn:       a.TitleEN,
		Label:         a.Label,
		Series:        a.Series,
		Director:      a.Director,
		BackdropUrl:   a.BackdropURL,
	}
}

func avsToProto(items []*AV) []*avv1.AV {
	result := make([]*avv1.AV, len(items))
	for i, a := range items {
		result[i] = avToProto(a)
	}
	return result
}

func avDetailToProto(d *AVDetail) *avv1.AVDetail {
	if d == nil {
		return nil
	}
	return &avv1.AVDetail{
		Av:        avToProto(d.AV),
		Url:       d.URL,
		TagIds:    d.TagIDs,
		StillUrls: d.StillURLs,
	}
}

func pageToProto(p *Page) *avv1.Page {
	if p == nil {
		return nil
	}
	return &avv1.Page{
		Items:    avsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

// ============ Proto → Model ============

func orderFieldFromProto(o avv1.OrderField) OrderField {
	switch o {
	case avv1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case avv1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case avv1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case avv1.OrderField_ORDER_FIELD_RELEASE_DATE:
		fallthrough
	default:
		return OrderByReleaseDate
	}
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
