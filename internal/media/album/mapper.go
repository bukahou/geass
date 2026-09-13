package album

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	albumv1 "github.com/bukahou/geass/gen/media/album/v1"
)

// ============ Album → Proto ============

func albumToProto(a *Album) *albumv1.Album {
	if a == nil {
		return nil
	}
	return &albumv1.Album{
		Id:       a.ID,
		Title:    a.Title,
		Artist:   a.Artist,
		Category: a.Category,
		CoverUrl: a.CoverURL,
		// folderPath 故意不传 (proto reserved 6, 内部实现细节)
		ReleaseDate:   timestampOrNil(a.ReleaseDate),
		TotalTracks:   a.TotalTracks,
		Description:   a.Description,
		PlayCount:     a.PlayCount,
		FavoriteCount: a.FavoriteCount,
		CreatedAt:     timestampOrNil(a.CreatedAt),
		UpdatedAt:     timestampOrNil(a.UpdatedAt),
	}
}

func albumsToProto(items []*Album) []*albumv1.Album {
	result := make([]*albumv1.Album, len(items))
	for i, a := range items {
		result[i] = albumToProto(a)
	}
	return result
}

func trackViewToProto(t *TrackView) *albumv1.Track {
	if t == nil || t.Track == nil {
		return nil
	}
	return &albumv1.Track{
		Id:            t.ID,
		AlbumId:       t.AlbumID,
		Title:         t.Title,
		Url:           t.URL,
		Duration:      t.Duration,
		TrackNum:      t.TrackNum,
		Lyrics:        t.Lyrics,
		PlayCount:     t.PlayCount,
		FavoriteCount: t.FavoriteCount,
		CreatedAt:     timestampOrNil(t.CreatedAt),
	}
}

func trackViewsToProto(items []*TrackView) []*albumv1.Track {
	result := make([]*albumv1.Track, len(items))
	for i, t := range items {
		result[i] = trackViewToProto(t)
	}
	return result
}

func albumDetailToProto(d *AlbumDetail) *albumv1.AlbumDetail {
	if d == nil {
		return nil
	}
	return &albumv1.AlbumDetail{
		Album:  albumToProto(d.Album),
		Tracks: trackViewsToProto(d.Tracks),
	}
}

func trackDetailToProto(d *TrackDetail) *albumv1.TrackDetail {
	if d == nil {
		return nil
	}
	return &albumv1.TrackDetail{
		Track: trackViewToProto(d.TrackView),
		Album: albumToProto(d.Album),
	}
}

func albumPageToProto(p *AlbumPage) *albumv1.AlbumPage {
	if p == nil {
		return nil
	}
	return &albumv1.AlbumPage{
		Items:    albumsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func trackPageToProto(p *TrackPage) *albumv1.TrackPage {
	if p == nil {
		return nil
	}
	return &albumv1.TrackPage{
		Items:    trackViewsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

// ============ Proto → Model ============

func orderFieldFromProto(o albumv1.OrderField) OrderField {
	switch o {
	case albumv1.OrderField_ORDER_FIELD_PLAY_COUNT:
		return OrderByPlayCount
	case albumv1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case albumv1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case albumv1.OrderField_ORDER_FIELD_RELEASE_DATE:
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
