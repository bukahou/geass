// mapper.go: favorite BFF 防腐层 (proto → 对外 DTO)。
package favorite

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass-go/gen/favorite/v1"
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

func toStatusDTO(s *favoritev1.FavoriteStatus) api.FavoriteStatus {
	if s == nil {
		return api.FavoriteStatus{}
	}
	return api.FavoriteStatus{IsFavorited: s.IsFavorited, Status: ptr(s.Status)}
}

func toMediaInfoDTO(m *favoritev1.MediaInfo) *api.MediaInfo {
	if m == nil {
		return nil
	}
	return &api.MediaInfo{
		Id:        m.Id,
		MediaType: m.MediaType,
		Title:     ptr(m.Title),
		CoverUrl:  ptr(m.CoverUrl),
	}
}

func toItemDTO(it *favoritev1.FavoriteItem) api.FavoriteItem {
	if it == nil {
		return api.FavoriteItem{}
	}
	return api.FavoriteItem{
		Id:        it.Id,
		MediaType: it.MediaType,
		MediaId:   it.MediaId,
		CreatedAt: timePtr(it.CreatedAt),
		MediaInfo: toMediaInfoDTO(it.MediaInfo),
	}
}

func toPageDTO(p *favoritev1.Page) api.FavoritePage {
	if p == nil {
		return api.FavoritePage{List: []api.FavoriteItem{}}
	}
	list := make([]api.FavoriteItem, 0, len(p.Items))
	for _, it := range p.Items {
		list = append(list, toItemDTO(it))
	}
	return api.FavoritePage{
		List:       list,
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}
