package favorite

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/listposition"
)

// ============ Favorite / View → Proto ============

func favoriteViewToProto(v *FavoriteView) *favoritev1.FavoriteItem {
	if v == nil || v.Favorite == nil {
		return nil
	}

	return &favoritev1.FavoriteItem{
		Id:              v.ID,
		UserId:          v.UserID.String(),
		MediaType:       v.MediaType,
		MediaId:         v.MediaID,
		CreatedAt:       timestampOrNil(v.CreatedAt),
		MediaInfo:       mediaInfoToProto(v.MediaInfo),
		MediaInfoFailed: v.MediaInfoFailed,
	}
}

func favoriteViewsToProto(views []*FavoriteView) []*favoritev1.FavoriteItem {
	result := make([]*favoritev1.FavoriteItem, len(views))
	for i, v := range views {
		result[i] = favoriteViewToProto(v)
	}
	return result
}

func pageToProto(p *Page) *favoritev1.Page {
	if p == nil {
		return nil
	}
	return &favoritev1.Page{
		Items:    favoriteViewsToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

// positionFromProto 没给为 nil。给了但缺时间的留成零值时间, 由 Valid 挡下 (⛔ 不当成没给)。
func positionFromProto(p *favoritev1.ListPosition) *listposition.Row {
	if p == nil {
		return nil
	}
	out := &listposition.Row{ID: p.GetId()}
	if at := p.GetCreatedAt(); at != nil {
		out.At = at.AsTime()
	}
	return out
}

func positionToProto(p *listposition.Row) *favoritev1.ListPosition {
	if p == nil {
		return nil
	}
	return &favoritev1.ListPosition{CreatedAt: timestamppb.New(p.At), Id: p.ID}
}

func mediaInfoToProto(info *client.MediaInfo) *favoritev1.MediaInfo {
	if info == nil {
		return nil
	}
	return &favoritev1.MediaInfo{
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

func statusToProto(s *StatusResult) *favoritev1.FavoriteStatus {
	if s == nil {
		return nil
	}
	return &favoritev1.FavoriteStatus{
		Status:      s.Status,
		IsFavorited: s.IsFavorited,
	}
}

// timestampOrNil 零值 time.Time 转 nil。
func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
