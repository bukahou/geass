package history

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/listposition"
)

// ============ History / View → Proto ============

func historyViewToProto(v *HistoryView) *historyv1.HistoryItem {
	if v == nil || v.History == nil {
		return nil
	}

	item := &historyv1.HistoryItem{
		Id:              v.ID,
		UserId:          v.UserID.String(),
		MediaType:       v.MediaType,
		MediaId:         v.MediaID,
		Episode:         v.Episode,
		WatchDuration:   v.WatchDuration,
		TotalDuration:   v.TotalDuration,
		ProgressPercent: v.ProgressPercent,
		IsCompleted:     v.IsCompleted,
		PlayedAt:        timestampOrNil(v.PlayedAt),
		MediaInfo:       mediaInfoToProto(v.MediaInfo),
		MediaInfoFailed: v.MediaInfoFailed,
	}
	if r, ok := v.RemainingSeconds(); ok {
		item.RemainingSeconds = &r
	}
	return item
}

// episodeProgressToProto 各集进度; 空切片返回 nil (没要各集或没有记录时 episodes 字段为空)。
func episodeProgressToProto(rows []*History) []*historyv1.EpisodeProgress {
	if len(rows) == 0 {
		return nil
	}
	out := make([]*historyv1.EpisodeProgress, 0, len(rows))
	for _, h := range rows {
		out = append(out, episodeProgressOf(h))
	}
	return out
}

// episodeProgressOf 一行 (一集) 的进度 → 契约。
func episodeProgressOf(h *History) *historyv1.EpisodeProgress {
	ep := &historyv1.EpisodeProgress{
		Episode:       h.Episode,
		WatchDuration: h.WatchDuration,
		// 契约里 0 = 未知; 负值同样是不知道
		TotalDuration:   max(h.TotalDuration, 0),
		ProgressPercent: h.ProgressPercent,
		IsCompleted:     h.IsCompleted,
	}
	if r, ok := h.RemainingSeconds(); ok {
		ep.RemainingSeconds = &r
	}
	// ⚠️ 0 也设: 不设的意思是「对方是没有这个字段的旧版本」
	resume := h.ResumeSeconds()
	ep.ResumeSeconds = &resume
	return ep
}

// mediaProgressToProto 几部作品各自最近播放的那一行 → 契约 (顺序不变)。
func mediaProgressToProto(rows []*History) []*historyv1.MediaProgress {
	out := make([]*historyv1.MediaProgress, 0, len(rows))
	for _, h := range rows {
		out = append(out, &historyv1.MediaProgress{MediaId: h.MediaID, Progress: episodeProgressOf(h), PlayedAt: timestamppb.New(h.PlayedAt)})
	}
	return out
}

func historyViewsToProto(views []*HistoryView) []*historyv1.HistoryItem {
	result := make([]*historyv1.HistoryItem, len(views))
	for i, v := range views {
		result[i] = historyViewToProto(v)
	}
	return result
}

func pageToProto(p *Page) *historyv1.Page {
	if p == nil {
		return nil
	}
	return &historyv1.Page{
		Items:    historyViewsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

// positionFromProto 没给为 nil。给了但缺时间的留成零值时间, 由 Valid 挡下 (⛔ 不当成没给)。
func positionFromProto(p *historyv1.ListPosition) *listposition.Row {
	if p == nil {
		return nil
	}
	out := &listposition.Row{ID: p.GetId()}
	if at := p.GetPlayedAt(); at != nil {
		out.At = at.AsTime()
	}
	return out
}

func positionToProto(p *listposition.Row) *historyv1.ListPosition {
	if p == nil {
		return nil
	}
	return &historyv1.ListPosition{PlayedAt: timestamppb.New(p.At), Id: p.ID}
}

func mediaInfoToProto(info *client.MediaInfo) *historyv1.MediaInfo {
	if info == nil {
		return nil
	}
	return &historyv1.MediaInfo{
		Id:              info.ID,
		Title:           info.Title,
		CoverUrl:        info.CoverURL,
		MediaType:       info.MediaType,
		BackdropUrl:     info.BackdropURL,
		ReleaseDate:     info.Meta.ReleaseDate,
		AddedAt:         info.Meta.AddedAt,
		Rating:          info.Meta.Rating,
		TotalEpisodes:   info.Meta.TotalEpisodes,
		IsCompleted:     info.Meta.IsCompleted,
		DurationSeconds: info.Meta.DurationSeconds,
		Code:            info.Meta.Code,
		WorkTitle:       info.Meta.WorkTitle,
		Cast:            info.Meta.Cast,
		CastCount:       info.Meta.CastCount,
		Maker:           info.Meta.Maker,
		Volume:          info.Meta.Volume,
		Series:          info.Meta.Series,
		Author:          info.Meta.Author,
		EpisodeNo:       info.Meta.EpisodeNo,
		SeasonNo:        info.Meta.SeasonNo,
		VoiceType:       info.Meta.VoiceType,
		Description:     info.Meta.Description,
	}
}

// timestampOrNil 零值 time.Time 转 nil。
func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
