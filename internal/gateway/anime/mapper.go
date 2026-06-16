// mapper.go 是 anime BFF 的防腐层: 把下游 media 服务的 proto 消息转成对外 REST DTO。
//
// 为什么要这一层 (而不是把 proto 直接序列化给前端):
//   - int64 语义: proto JSON 把 int64 编码成 string ("1"), 对外 DTO 用 number (1)
//   - 结构扁平: proto EpisodeView{episode:{...}, url} 嵌套 → DTO 平铺 (id/animeId/...)
//   - 分页换形: proto Page{items} → DTO AnimePage{list} + 补 totalPages
//   - 解耦: 内部 proto 字段怎么改, 只在这里改一处, 对外契约 (gateway.yaml) 不变
package anime

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass-v3/gen/media/anime/v1"
	tagv1 "github.com/bukahou/geass-v3/gen/media/tag/v1"
	api "github.com/bukahou/geass-v3/gen/openapi"
)

// ptr 把任意值包成指针 (DTO 的可选字段统一用指针, 让 JSON 形状稳定)。
//
// 设计取舍: 对外契约偏好"形状稳定" > "最小载荷"。即使值为零 (viewCount=0),
// 也照常输出 (而非靠 omitempty 省略), 前端永远能拿到字段, 不必判 undefined。
func ptr[T any](v T) *T { return &v }

// timePtr 把 proto Timestamp 转成 *time.Time。
// 仅当下游真的没给值 (nil) 时才返回 nil → 对外 JSON 字段缺省 (releaseDate 可空)。
func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

// toAnimeDTO 把 proto Anime → 对外 DTO Anime。
func toAnimeDTO(p *animev1.Anime) api.Anime {
	if p == nil {
		return api.Anime{}
	}
	return api.Anime{
		Id:            p.Id,
		TitleCn:       p.TitleCn,
		TitleJp:       ptr(p.TitleJp),
		TitleEn:       ptr(p.TitleEn),
		Description:   ptr(p.Description),
		CoverUrl:      p.CoverUrl,
		AnimeType:     ptr(p.AnimeType),
		TotalEpisodes: ptr(p.TotalEpisodes),
		IsCompleted:   ptr(p.IsCompleted),
		Studio:        ptr(p.Studio),
		Director:      ptr(p.Director),
		ReleaseDate:   timePtr(p.ReleaseDate),
		Season:        ptr(p.Season),
		ViewCount:     ptr(p.ViewCount),
		FavoriteCount: ptr(p.FavoriteCount),
		Rating:        ptr(p.Rating),
		CreatedAt:     timePtr(p.CreatedAt),
		UpdatedAt:     timePtr(p.UpdatedAt),
	}
}

// toEpisodeDTO 把 proto EpisodeView (嵌套 Episode) 拍平成对外 DTO EpisodeView。
func toEpisodeDTO(p *animev1.EpisodeView) api.EpisodeView {
	if p == nil {
		return api.EpisodeView{}
	}
	dto := api.EpisodeView{Url: p.Url}
	if ep := p.Episode; ep != nil {
		dto.Id = ep.Id
		dto.AnimeId = ptr(ep.AnimeId)
		dto.EpisodeNum = ep.EpisodeNum
		dto.Title = ptr(ep.Title)
	}
	return dto
}

// toEpisodeDTOs 批量转换集列表 (保证非 nil, 空列表输出 [])。
func toEpisodeDTOs(ps []*animev1.EpisodeView) []api.EpisodeView {
	out := make([]api.EpisodeView, 0, len(ps))
	for _, p := range ps {
		out = append(out, toEpisodeDTO(p))
	}
	return out
}

// toAnimeDetailDTO 把 proto AnimeDetail → 对外 DTO AnimeDetail (主体 + 集 + tagIds)。
func toAnimeDetailDTO(p *animev1.AnimeDetail) api.AnimeDetail {
	if p == nil {
		return api.AnimeDetail{Episodes: []api.EpisodeView{}, TagIds: []int64{}}
	}
	tagIDs := p.TagIds
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	return api.AnimeDetail{
		Anime:    toAnimeDTO(p.Anime),
		Episodes: toEpisodeDTOs(p.Episodes),
		TagIds:   tagIDs,
	}
}

// toAnimePageDTO 把 proto Page → 对外 DTO AnimePage (换 list 字段名 + 补 totalPages)。
func toAnimePageDTO(p *animev1.Page) api.AnimePage {
	if p == nil {
		return api.AnimePage{List: []api.Anime{}}
	}
	list := make([]api.Anime, 0, len(p.Items))
	for _, a := range p.Items {
		list = append(list, toAnimeDTO(a))
	}
	return api.AnimePage{
		List:       list,
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

// totalPages 算总页数 = ceil(total / pageSize)。pageSize 非法时返 0 防除零。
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
