// mapper.go: movie BFF 防腐层 (proto → 对外 DTO)。
package movie

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	moviev1 "github.com/bukahou/geass-v3/gen/media/movie/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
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

func toMovieDTO(p *moviev1.Movie) api.Movie {
	if p == nil {
		return api.Movie{}
	}
	return api.Movie{
		Id:            p.Id,
		TitleCn:       p.TitleCn,
		TitleOriginal: ptr(p.TitleOriginal),
		ReleaseDate:   timePtr(p.ReleaseDate),
		Runtime:       ptr(p.Runtime),
		Country:       ptr(p.Country),
		Language:      ptr(p.Language),
		Director:      ptr(p.Director),
		Writers:       ptr(p.Writers),
		Actors:        ptr(p.Actors),
		Tagline:       ptr(p.Tagline),
		Description:   ptr(p.Description),
		CoverUrl:      ptr(p.CoverUrl),
		BackdropUrl:   ptr(p.BackdropUrl),
		Rating:        ptr(p.Rating),
		TmdbId:        ptr(p.TmdbId),
		ImdbId:        ptr(p.ImdbId),
		Resolution:    ptr(p.Resolution),
		ViewCount:     ptr(p.ViewCount),
		FavoriteCount: ptr(p.FavoriteCount),
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
	}
}

func toMovieDTOs(ps []*moviev1.Movie) []api.Movie {
	out := make([]api.Movie, 0, len(ps))
	for _, p := range ps {
		out = append(out, toMovieDTO(p))
	}
	return out
}

func toEpisodeDTOs(eps []*moviev1.Episode) []api.MovieEpisode {
	out := make([]api.MovieEpisode, 0, len(eps))
	for _, e := range eps {
		out = append(out, api.MovieEpisode{Num: e.Num, Url: e.Url})
	}
	return out
}

func toMovieDetailDTO(p *moviev1.MovieDetail) api.MovieDetail {
	if p == nil {
		return api.MovieDetail{Episodes: []api.MovieEpisode{}, TagIds: []int64{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return api.MovieDetail{
		Movie:    toMovieDTO(p.Movie),
		Episodes: toEpisodeDTOs(p.Episodes),
		TagIds:   tagIDs,
	}
}

func toMoviePageDTO(p *moviev1.Page) api.MoviePage {
	if p == nil {
		return api.MoviePage{List: []api.Movie{}}
	}
	return api.MoviePage{
		List:       toMovieDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

func toTagDTOs(ps []*tagv1.Tag) []api.Tag {
	out := make([]api.Tag, 0, len(ps))
	for _, p := range ps {
		if p == nil {
			continue
		}
		out = append(out, api.Tag{Id: p.Id, Name: p.Name, TagType: p.TagType})
	}
	return out
}
