package clip

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// mapper.go: GORM model ↔ proto message 转换。

func clipToProto(c *Clip) *clipv1.Clip {
	if c == nil {
		return nil
	}
	return &clipv1.Clip{
		Id:          c.ID,
		Title:       c.Title,
		Description: c.Description,
		CoverUrl:    c.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 5, 6)。
		Maker:         c.Maker,
		Actors:        c.Actors,
		TotalEpisodes: c.TotalEpisodes,
		ReleaseDate:   timestampOrNil(c.ReleaseDate),
		ViewCount:     c.ViewCount,
		FavoriteCount: c.FavoriteCount,
		CreatedAt:     timestampOrNil(shared.DatetimeUTC(c.CreatedAt)),
		UpdatedAt:     timestampOrNil(c.UpdatedAt),
		IsAmateur:     c.Maker == "", // 派生: maker 空 = 网友自制
	}
}

func clipsToProto(items []*Clip) []*clipv1.Clip {
	result := make([]*clipv1.Clip, len(items))
	for i, c := range items {
		result[i] = clipToProto(c)
	}
	return result
}

func episodesToProto(eps []Episode) []*clipv1.Episode {
	out := make([]*clipv1.Episode, len(eps))
	for i, e := range eps {
		out[i] = &clipv1.Episode{Num: e.Num, Url: e.URL}
	}
	return out
}

func clipDetailToProto(d *ClipDetail) *clipv1.ClipDetail {
	if d == nil {
		return nil
	}
	return &clipv1.ClipDetail{
		Clip:     clipToProto(d.Clip),
		Episodes: episodesToProto(d.Episodes),
		TagIds:   d.TagIDs,
	}
}

func pageToProto(p *Page) *clipv1.Page {
	if p == nil {
		return nil
	}
	return &clipv1.Page{
		Items:    clipsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func orderFieldFromProto(o clipv1.OrderField) OrderField {
	switch o {
	case clipv1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case clipv1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case clipv1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case clipv1.OrderField_ORDER_FIELD_RELEASE_DATE:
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
