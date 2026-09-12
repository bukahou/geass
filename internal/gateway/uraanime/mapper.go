// mapper.go: uraanime BFF 防腐层 (单视频, UraAnimeDetail 含单 url)。
package uraanime

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi"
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

func toUraAnimeDTO(p *uraanimev1.UraAnime) api.UraAnime {
	if p == nil {
		return api.UraAnime{}
	}
	return api.UraAnime{
		Id:          p.Id,
		TitleJp:     p.TitleJp,
		CoverUrl:    p.CoverUrl,
		Description: ptr(p.Description),
		Series:      ptr(p.Series),
		// ⚠️ v1 契约【冻结】, 字段仍叫 studio —— 但取值来自改名后的 Maker。
		// 它装的一直就是发行商, 只是 v1 当初起错了名; ⛔ 不为此 churn 冻结契约。
		Studio:      ptr(p.Maker),
		ReleaseDate: timePtr(p.ReleaseDate),
		// ⛔ Episodes 不再填充 —— DB 列已删。v1 契约里它是可选字段, 省略即可。
		Duration:      ptr(p.Duration),
		ViewCount:     ptr(p.ViewCount),
		FavoriteCount: ptr(p.FavoriteCount),
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
	}
}

func toUraAnimeDTOs(ps []*uraanimev1.UraAnime) []api.UraAnime {
	out := make([]api.UraAnime, 0, len(ps))
	for _, p := range ps {
		out = append(out, toUraAnimeDTO(p))
	}
	return out
}

func toUraAnimeDetailDTO(p *uraanimev1.UraAnimeDetail) api.UraAnimeDetail {
	if p == nil {
		return api.UraAnimeDetail{TagIds: []int64{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return api.UraAnimeDetail{
		UraAnime: toUraAnimeDTO(p.UraAnime),
		Url:      p.Url,
		TagIds:   tagIDs,
	}
}

func toUraAnimePageDTO(p *uraanimev1.Page) api.UraAnimePage {
	if p == nil {
		return api.UraAnimePage{List: []api.UraAnime{}}
	}
	return api.UraAnimePage{
		List:       toUraAnimeDTOs(p.Items),
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}
