package uraanime

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
)

// mapper.go: GORM model ↔ proto message 双向转换。

func uraAnimeToProto(u *UraAnime) *uraanimev1.UraAnime {
	if u == nil {
		return nil
	}
	return &uraanimev1.UraAnime{
		Id:          u.ID,
		TitleJp:     u.TitleJP,
		Description: u.Description,
		CoverUrl:    u.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 5, 6)。
		Series:        u.Series,
		Maker:         u.Maker,
		ReleaseDate:   timestampOrNil(u.ReleaseDate),
		Duration:      u.Duration,
		ViewCount:     u.ViewCount,
		FavoriteCount: u.FavoriteCount,
		CreatedAt:     timestampOrNil(u.CreatedAt),
		UpdatedAt:     timestampOrNil(u.UpdatedAt),
		Resolution:    u.Resolution,
	}
}

func uraAnimesToProto(items []*UraAnime) []*uraanimev1.UraAnime {
	result := make([]*uraanimev1.UraAnime, len(items))
	for i, u := range items {
		result[i] = uraAnimeToProto(u)
	}
	return result
}

func uraAnimeDetailToProto(d *UraAnimeDetail) *uraanimev1.UraAnimeDetail {
	if d == nil {
		return nil
	}
	return &uraanimev1.UraAnimeDetail{
		UraAnime:  uraAnimeToProto(d.UraAnime),
		Url:       d.URL,
		TagIds:    d.TagIDs,
		StillUrls: d.StillURLs,
	}
}

func pageToProto(p *Page) *uraanimev1.Page {
	if p == nil {
		return nil
	}
	return &uraanimev1.Page{
		Items:    uraAnimesToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func orderFieldFromProto(o uraanimev1.OrderField) OrderField {
	switch o {
	case uraanimev1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case uraanimev1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case uraanimev1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case uraanimev1.OrderField_ORDER_FIELD_RELEASE_DATE:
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
