// mapper.go: av BFF 防腐层 (单视频, AvDetail 含单 url 无 episodes)。
package av

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	avv1 "github.com/bukahou/geass-v3/gen/media/av/v1"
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

// toTagDTO 把下游 proto Tag → 对外 DTO Tag (id/name/tagType, 跟 /api/tags 同结构)。
func toTagDTO(p *tagv1.Tag) api.Tag {
	if p == nil {
		return api.Tag{}
	}
	return api.Tag{
		Id:      p.Id,
		Name:    p.Name,
		TagType: p.TagType,
	}
}

// toTagDTOs 批量转换标签 (保证非 nil, 空列表输出 [])。
func toTagDTOs(ps []*tagv1.Tag) []api.Tag {
	out := make([]api.Tag, 0, len(ps))
	for _, p := range ps {
		out = append(out, toTagDTO(p))
	}
	return out
}

func toAvDTO(p *avv1.AV) api.Av {
	if p == nil {
		return api.Av{}
	}
	return api.Av{
		Id:            p.Id,
		Code:          p.Code,
		Title:         p.Title,
		CoverUrl:      p.CoverUrl,
		Actress:       ptr(p.Actress),
		Maker:         ptr(p.Maker),
		Duration:      ptr(p.Duration),
		ReleaseDate:   timePtr(p.ReleaseDate),
		ViewCount:     ptr(p.ViewCount),
		FavoriteCount: ptr(p.FavoriteCount),
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
		TitleEn:       ptr(p.TitleEn),
		Label:         ptr(p.Label),
		Series:        ptr(p.Series),
		Director:      ptr(p.Director),
	}
}

func toAvDTOs(ps []*avv1.AV) []api.Av {
	out := make([]api.Av, 0, len(ps))
	for _, p := range ps {
		out = append(out, toAvDTO(p))
	}
	return out
}

func toAvDetailDTO(p *avv1.AVDetail) api.AvDetail {
	if p == nil {
		return api.AvDetail{TagIds: []int64{}, StillUrls: []string{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	stillURLs := p.StillUrls
	if stillURLs == nil {
		stillURLs = []string{}
	}
	return api.AvDetail{
		Av:        toAvDTO(p.Av),
		Url:       p.Url,
		TagIds:    tagIDs,
		StillUrls: stillURLs,
	}
}

func toAvPageDTO(p *avv1.Page) api.AvPage {
	if p == nil {
		return api.AvPage{List: []api.Av{}}
	}
	return api.AvPage{
		List:       toAvDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}
