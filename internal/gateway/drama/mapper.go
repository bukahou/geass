// mapper.go 是 drama BFF 的防腐层: proto → 对外 REST DTO。
//
// 跟 anime/mapper.go 平行。差异 (drama proto 既定):
//   - Drama 有 country/titleOriginal, 无 studio/director/season/rating
//   - EpisodeURL 只有 episodeNum + url (无 id/dramaId/title)
//
// 注: ptr/timePtr/totalPages 与 anime 包重复; 待第 3 个资源 (av) 时抽到 pkg。
package drama

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	dramav1 "github.com/bukahou/geass-v3/gen/media/drama/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
)

// ptr 把任意值包成指针 (DTO 可选字段统一指针, JSON 形状稳定, 零值照常输出)。
func ptr[T any](v T) *T { return &v }

// timePtr 把 proto Timestamp 转成 *time.Time (nil 时返 nil → 字段缺省)。
func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

// toDramaDTO 把 proto Drama → 对外 DTO Drama。
func toDramaDTO(p *dramav1.Drama) api.Drama {
	if p == nil {
		return api.Drama{}
	}
	return api.Drama{
		Id:             p.Id,
		TitleCn:        p.TitleCn,
		TitleOriginal:  ptr(p.TitleOriginal),
		Description:    ptr(p.Description),
		CoverUrl:       p.CoverUrl,
		DramaType:      ptr(p.DramaType),
		Country:        ptr(p.Country),
		TotalEpisodes:  ptr(p.TotalEpisodes),
		IsCompleted:    ptr(p.IsCompleted),
		ReleaseDate:    timePtr(p.ReleaseDate),
		ViewCount:      ptr(p.ViewCount),
		FavoriteCount:  ptr(p.FavoriteCount),
		CreatedAt:      timePtr(p.CreatedAt),
		UpdatedAt:      timePtr(p.UpdatedAt),
		SeasonNumber:   ptr(p.SeasonNumber),
		Director:       ptr(p.Director),
		Actors:         ptr(p.Actors),
		Rating:         ptr(p.Rating),
		BackdropUrl:    ptr(p.BackdropUrl),
		EpisodeRuntime: ptr(p.EpisodeRuntime),
		EndDate:        timePtr(p.EndDate),
	}
}

// toDramaEpisodeDTO 把 proto EpisodeURL → 对外 DTO DramaEpisode (只 num + url)。
func toDramaEpisodeDTO(p *dramav1.EpisodeView) api.DramaEpisode {
	if p == nil {
		return api.DramaEpisode{}
	}
	return api.DramaEpisode{
		EpisodeNum: p.EpisodeNum,
		Url:        p.Url,
		Title:      ptr(p.Title),
	}
}

// toDramaEpisodeDTOs 批量转换集列表 (保证非 nil)。
func toDramaEpisodeDTOs(ps []*dramav1.EpisodeView) []api.DramaEpisode {
	out := make([]api.DramaEpisode, 0, len(ps))
	for _, p := range ps {
		out = append(out, toDramaEpisodeDTO(p))
	}
	return out
}

// toDramaDetailDTO 把 proto DramaDetail → 对外 DTO DramaDetail。
func toDramaDetailDTO(p *dramav1.DramaDetail) api.DramaDetail {
	if p == nil {
		return api.DramaDetail{Episodes: []api.DramaEpisode{}, TagIds: []int64{}, StillUrls: []string{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	// protojson 会把空 repeated 省略成 nil, 但对外 required 字段不能是 null。
	stillURLs := p.StillUrls
	if stillURLs == nil {
		stillURLs = []string{}
	}
	return api.DramaDetail{
		Drama:     toDramaDTO(p.Drama),
		Episodes:  toDramaEpisodeDTOs(p.Episodes),
		TagIds:    tagIDs,
		StillUrls: stillURLs,
	}
}

// toDramaPageDTO 把 proto Page → 对外 DTO DramaPage (换 list 字段名 + 补 totalPages)。
func toDramaPageDTO(p *dramav1.Page) api.DramaPage {
	if p == nil {
		return api.DramaPage{List: []api.Drama{}}
	}
	list := make([]api.Drama, 0, len(p.Items))
	for _, d := range p.Items {
		list = append(list, toDramaDTO(d))
	}
	return api.DramaPage{
		List:       list,
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

// totalPages 算总页数 = ceil(total / pageSize)。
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
