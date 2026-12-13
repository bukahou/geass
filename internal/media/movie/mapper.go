package movie

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// mapper.go: GORM model ↔ proto message 转换。

func movieToProto(m *Movie) *moviev1.Movie {
	if m == nil {
		return nil
	}
	return &moviev1.Movie{
		Id:            m.ID,
		TitleCn:       m.TitleCn,
		TitleOriginal: m.TitleOriginal,
		ReleaseDate:   timestampOrNil(m.ReleaseDate),
		Runtime:       m.Runtime,
		Country:       m.Country,
		Language:      m.Language,
		Director:      m.Director,
		Writers:       m.Writers,
		Actors:        m.Actors,
		Tagline:       m.Tagline,
		Description:   m.Description,
		CoverUrl:      m.CoverURL,
		BackdropUrl:   m.BackdropURL,
		Rating:        m.Rating,
		TmdbId:        m.TmdbID,
		ImdbId:        m.ImdbID,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 18, 19)。
		Resolution:    m.Resolution,
		ViewCount:     m.ViewCount,
		FavoriteCount: m.FavoriteCount,
		CreatedAt:     timestampOrNil(shared.DatetimeUTC(m.CreatedAt)),
		UpdatedAt:     timestampOrNil(m.UpdatedAt),
	}
}

func moviesToProto(items []*Movie) []*moviev1.Movie {
	result := make([]*moviev1.Movie, len(items))
	for i, m := range items {
		result[i] = movieToProto(m)
	}
	return result
}

func episodesToProto(eps []Episode) []*moviev1.Episode {
	out := make([]*moviev1.Episode, len(eps))
	for i, e := range eps {
		out[i] = &moviev1.Episode{Num: e.Num, Url: e.URL}
	}
	return out
}

func movieDetailToProto(d *MovieDetail) *moviev1.MovieDetail {
	if d == nil {
		return nil
	}
	return &moviev1.MovieDetail{
		Movie:    movieToProto(d.Movie),
		Episodes: episodesToProto(d.Episodes),
		TagIds:   d.TagIDs,
	}
}

func pageToProto(p *Page) *moviev1.Page {
	if p == nil {
		return nil
	}
	return &moviev1.Page{
		Items:    moviesToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func orderFieldFromProto(o moviev1.OrderField) OrderField {
	switch o {
	case moviev1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case moviev1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case moviev1.OrderField_ORDER_FIELD_RATING:
		return OrderByRating
	case moviev1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case moviev1.OrderField_ORDER_FIELD_RELEASE_DATE:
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
