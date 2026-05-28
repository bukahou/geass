// mapper.go 是 album BFF 的防腐层: proto → 对外 REST DTO (Album + Track 双实体)。
// Track.url 是服务端拼好的完整音频 URL (替代前端旧的 buildAudioUrl(filePath))。
//
// 注: ptr/timePtr/totalPages 与 anime/drama 包重复, 待资源全迁完统一抽到 pkg。
package album

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	albumv1 "github.com/bukahou/geass-go/gen/media/album/v1"
	api "github.com/bukahou/geass-go/gen/openapi"
)

func ptr[T any](v T) *T { return &v }

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func totalPages(total int64, pageSize int32) int32 {
	if pageSize <= 0 {
		return 0
	}
	return int32((total + int64(pageSize) - 1) / int64(pageSize))
}

func toAlbumDTO(p *albumv1.Album) api.Album {
	if p == nil {
		return api.Album{}
	}
	return api.Album{
		Id:            p.Id,
		Title:         p.Title,
		Artist:        p.Artist,
		Category:      ptr(p.Category),
		CoverUrl:      ptr(p.CoverUrl),
		ReleaseDate:   timePtr(p.ReleaseDate),
		TotalTracks:   p.TotalTracks,
		Description:   ptr(p.Description),
		PlayCount:     p.PlayCount,
		FavoriteCount: p.FavoriteCount,
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
	}
}

func toTrackDTO(p *albumv1.Track) api.Track {
	if p == nil {
		return api.Track{}
	}
	return api.Track{
		Id:            p.Id,
		AlbumId:       p.AlbumId,
		Title:         p.Title,
		Url:           p.Url,
		Duration:      ptr(p.Duration),
		TrackNum:      ptr(p.TrackNum),
		Lyrics:        ptr(p.Lyrics),
		PlayCount:     p.PlayCount,
		FavoriteCount: p.FavoriteCount,
		CreatedAt:     timePtr(p.CreatedAt),
	}
}

func toAlbumDTOs(ps []*albumv1.Album) []api.Album {
	out := make([]api.Album, 0, len(ps))
	for _, p := range ps {
		out = append(out, toAlbumDTO(p))
	}
	return out
}

func toTrackDTOs(ps []*albumv1.Track) []api.Track {
	out := make([]api.Track, 0, len(ps))
	for _, p := range ps {
		out = append(out, toTrackDTO(p))
	}
	return out
}

func toAlbumDetailDTO(p *albumv1.AlbumDetail) api.AlbumDetail {
	if p == nil {
		return api.AlbumDetail{Tracks: []api.Track{}}
	}
	return api.AlbumDetail{
		Album:  toAlbumDTO(p.Album),
		Tracks: toTrackDTOs(p.Tracks),
	}
}

func toTrackDetailDTO(p *albumv1.TrackDetail) api.TrackDetail {
	if p == nil {
		return api.TrackDetail{}
	}
	d := api.TrackDetail{Track: toTrackDTO(p.Track)}
	if p.Album != nil {
		a := toAlbumDTO(p.Album)
		d.Album = &a
	}
	return d
}

func toAlbumPageDTO(p *albumv1.AlbumPage) api.AlbumPage {
	if p == nil {
		return api.AlbumPage{List: []api.Album{}}
	}
	return api.AlbumPage{
		List:       toAlbumDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

func toTrackPageDTO(p *albumv1.TrackPage) api.TrackPage {
	if p == nil {
		return api.TrackPage{List: []api.Track{}}
	}
	return api.TrackPage{
		List:       toTrackDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}
