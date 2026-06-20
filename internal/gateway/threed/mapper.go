// mapper.go: threed BFF 防腐层 (proto → 对外 DTO)。
package threed

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	threedv1 "github.com/bukahou/geass-v3/gen/media/threed/v1"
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

func toThreedDTO(p *threedv1.Threed) api.Threed {
	if p == nil {
		return api.Threed{}
	}
	return api.Threed{
		Id:            p.Id,
		Title:         p.Title,
		TotalEpisodes: p.TotalEpisodes,
		IsAmateur:     p.IsAmateur,
		Description:   ptr(p.Description),
		CoverUrl:      ptr(p.CoverUrl),
		Studio:        ptr(p.Studio),
		ReleaseDate:   timePtr(p.ReleaseDate),
		ViewCount:     ptr(p.ViewCount),
		FavoriteCount: ptr(p.FavoriteCount),
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
	}
}

func toThreedDTOs(ps []*threedv1.Threed) []api.Threed {
	out := make([]api.Threed, 0, len(ps))
	for _, p := range ps {
		out = append(out, toThreedDTO(p))
	}
	return out
}

func toEpisodeDTOs(eps []*threedv1.Episode) []api.ThreedEpisode {
	out := make([]api.ThreedEpisode, 0, len(eps))
	for _, e := range eps {
		out = append(out, api.ThreedEpisode{Num: e.Num, Url: e.Url})
	}
	return out
}

func toThreedDetailDTO(p *threedv1.ThreedDetail) api.ThreedDetail {
	if p == nil {
		return api.ThreedDetail{Episodes: []api.ThreedEpisode{}, TagIds: []int64{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return api.ThreedDetail{
		Threed:   toThreedDTO(p.Threed),
		Episodes: toEpisodeDTOs(p.Episodes),
		TagIds:   tagIDs,
	}
}

func toThreedPageDTO(p *threedv1.Page) api.ThreedPage {
	if p == nil {
		return api.ThreedPage{List: []api.Threed{}}
	}
	return api.ThreedPage{
		List:       toThreedDTOs(p.Items),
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
