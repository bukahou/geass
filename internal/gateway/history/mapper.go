// mapper.go: history BFF 防腐层 (proto → 对外 DTO)。
package history

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	historyv1 "github.com/bukahou/geass-go/gen/history/v1"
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

func toMediaInfoDTO(m *historyv1.MediaInfo) *api.MediaInfo {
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

func toItemDTO(it *historyv1.HistoryItem) api.HistoryItem {
	if it == nil {
		return api.HistoryItem{}
	}
	return api.HistoryItem{
		Id:              it.Id,
		MediaType:       it.MediaType,
		MediaId:         it.MediaId,
		Episode:         ptr(it.Episode),
		WatchDuration:   ptr(it.WatchDuration),
		TotalDuration:   ptr(it.TotalDuration),
		ProgressPercent: it.ProgressPercent,
		IsCompleted:     it.IsCompleted,
		PlayedAt:        timePtr(it.PlayedAt),
		MediaInfo:       toMediaInfoDTO(it.MediaInfo),
	}
}

func toPageDTO(p *historyv1.Page) api.HistoryPage {
	if p == nil {
		return api.HistoryPage{List: []api.HistoryItem{}}
	}
	list := make([]api.HistoryItem, 0, len(p.Items))
	for _, it := range p.Items {
		list = append(list, toItemDTO(it))
	}
	return api.HistoryPage{
		List:       list,
		Total:      p.Total,
		Page:       p.Page,
		PageSize:   p.PageSize,
		TotalPages: totalPages(p.Total, p.PageSize),
	}
}

func toProgressResultDTO(r *historyv1.UpdateProgressResponse) api.ProgressResult {
	if r == nil {
		return api.ProgressResult{}
	}
	return api.ProgressResult{ProgressPercent: r.ProgressPercent, IsCompleted: r.IsCompleted}
}
