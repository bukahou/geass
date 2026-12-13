package threed

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// mapper.go: GORM model ↔ proto message 转换。

// sourceManual 是 source 列里"网友作品"的字面值 (另一个值是 fanza_doujin)。
const sourceManual = "manual"

func threedToProto(t *Threed) *threedv1.Threed {
	if t == nil {
		return nil
	}
	return &threedv1.Threed{
		Id:          t.ID,
		Title:       t.Title,
		Description: t.Description,
		CoverUrl:    t.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 5, 6)。
		Studio:        t.Studio,
		TotalEpisodes: t.TotalEpisodes,
		ReleaseDate:   timestampOrNil(t.ReleaseDate),
		ViewCount:     t.ViewCount,
		FavoriteCount: t.FavoriteCount,
		CreatedAt:     timestampOrNil(shared.DatetimeUTC(t.CreatedAt)),
		UpdatedAt:     timestampOrNil(t.UpdatedAt),
		// 派生: source = manual 即网友作品。⚠️ 2026-10-05 前按 "studio 空" 判, 数据整理后网友作品也填了作者名,
		// 按旧判据会全部变成 false。
		IsAmateur:   t.Source == sourceManual,
		Series:      t.Series,
		Volume:      t.Volume,
		BackdropUrl: t.BackdropURL,
	}
}

func threedsToProto(items []*Threed) []*threedv1.Threed {
	result := make([]*threedv1.Threed, len(items))
	for i, t := range items {
		result[i] = threedToProto(t)
	}
	return result
}

func episodesToProto(eps []Episode) []*threedv1.Episode {
	out := make([]*threedv1.Episode, len(eps))
	for i, e := range eps {
		out[i] = &threedv1.Episode{Num: e.Num, Url: e.URL}
	}
	return out
}

func threedDetailToProto(d *ThreedDetail) *threedv1.ThreedDetail {
	if d == nil {
		return nil
	}
	return &threedv1.ThreedDetail{
		Threed:    threedToProto(d.Threed),
		Episodes:  episodesToProto(d.Episodes),
		TagIds:    d.TagIDs,
		StillUrls: d.StillURLs,
	}
}

func pageToProto(p *Page) *threedv1.Page {
	if p == nil {
		return nil
	}
	return &threedv1.Page{
		Items:    threedsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func orderFieldFromProto(o threedv1.OrderField) OrderField {
	switch o {
	case threedv1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case threedv1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case threedv1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case threedv1.OrderField_ORDER_FIELD_RELEASE_DATE:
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
