// mapper.go: clip BFF 防腐层 (proto → 对外 DTO)。
package clip

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	clipv1 "github.com/bukahou/geass-v3/gen/media/clip/v1"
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

func toClipDTO(p *clipv1.Clip) api.Clip {
	if p == nil {
		return api.Clip{}
	}
	return api.Clip{
		Id:            p.Id,
		Title:         p.Title,
		TotalEpisodes: p.TotalEpisodes,
		IsAmateur:     p.IsAmateur,
		Description:   ptr(p.Description),
		CoverUrl:      ptr(p.CoverUrl),
		Maker:         ptr(p.Maker),
		Actors:        ptr(p.Actors),
		ReleaseDate:   timePtr(p.ReleaseDate),
		ViewCount:     ptr(p.ViewCount),
		FavoriteCount: ptr(p.FavoriteCount),
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
	}
}

func toClipDTOs(ps []*clipv1.Clip) []api.Clip {
	out := make([]api.Clip, 0, len(ps))
	for _, p := range ps {
		out = append(out, toClipDTO(p))
	}
	return out
}

func toEpisodeDTOs(eps []*clipv1.Episode) []api.ClipEpisode {
	out := make([]api.ClipEpisode, 0, len(eps))
	for _, e := range eps {
		out = append(out, api.ClipEpisode{Num: e.Num, Url: e.Url})
	}
	return out
}

func toClipDetailDTO(p *clipv1.ClipDetail) api.ClipDetail {
	if p == nil {
		return api.ClipDetail{Episodes: []api.ClipEpisode{}, TagIds: []int64{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return api.ClipDetail{
		Clip:     toClipDTO(p.Clip),
		Episodes: toEpisodeDTOs(p.Episodes),
		TagIds:   tagIDs,
	}
}

func toClipPageDTO(p *clipv1.Page) api.ClipPage {
	if p == nil {
		return api.ClipPage{List: []api.Clip{}}
	}
	return api.ClipPage{
		List:       toClipDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

func toTagDTO(p *tagv1.Tag) api.Tag {
	if p == nil {
		return api.Tag{}
	}
	return api.Tag{Id: p.Id, Name: p.Name, TagType: p.TagType}
}

func toTagDTOs(ps []*tagv1.Tag) []api.Tag {
	out := make([]api.Tag, 0, len(ps))
	for _, p := range ps {
		out = append(out, toTagDTO(p))
	}
	return out
}
