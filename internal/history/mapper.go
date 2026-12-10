package history

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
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
	}
	return item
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
