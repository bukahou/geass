package drama

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
)

// mapper.go: GORM model ↔ proto message 双向转换。
//
// 跟 anime/mapper.go 比, drama 转换简单一些 (无 Episode struct, 但有 EpisodeURL)。
//
// 命名差异: Go idiom (TitleCN/CoverURL/TagIDs) vs proto camelCase (TitleCn/CoverUrl/TagIds)。

// ============ Model → Proto ============

func dramaToProto(d *Drama) *dramav1.Drama {
	if d == nil {
		return nil
	}
	return &dramav1.Drama{
		Id:            d.ID,
		TitleCn:       d.TitleCN,
		TitleOriginal: d.TitleOriginal,
		Description:   d.Description,
		CoverUrl:      d.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 6, 7, 是 service 内部实现细节)。
		DramaType:     d.DramaType,
		Country:       d.Country,
		TotalEpisodes: d.TotalEpisodes,
		IsCompleted:   d.IsCompleted,
		ReleaseDate:   timestampOrNil(d.ReleaseDate),
		ViewCount:     d.ViewCount,
		FavoriteCount: d.FavoriteCount,
		CreatedAt:     timestampOrNil(d.CreatedAt),
		UpdatedAt:     timestampOrNil(d.UpdatedAt),
		// TMDb 扩列 (tmdb_id / stills_count 不出契约: 前者是外部键, 后者以 still_urls 形式出)。
		SeasonNumber:   d.SeasonNumber,
		Director:       d.Director,
		Actors:         d.Actors,
		Rating:         d.Rating,
		BackdropUrl:    d.BackdropURL,
		EpisodeRuntime: d.EpisodeRuntime,
		EndDate:        timestampOrNil(d.EndDate),
	}
}

func dramasToProto(items []*Drama) []*dramav1.Drama {
	result := make([]*dramav1.Drama, len(items))
	for i, d := range items {
		result[i] = dramaToProto(d)
	}
	return result
}

func episodeViewToProto(e *EpisodeView) *dramav1.EpisodeView {
	if e == nil {
		return nil
	}
	return &dramav1.EpisodeView{
		EpisodeNum: e.EpisodeNum,
		Url:        e.URL,
		Title:      e.Title,
	}
}

func episodeViewsToProto(items []*EpisodeView) []*dramav1.EpisodeView {
	result := make([]*dramav1.EpisodeView, len(items))
	for i, e := range items {
		result[i] = episodeViewToProto(e)
	}
	return result
}

func dramaDetailToProto(d *DramaDetail) *dramav1.DramaDetail {
	if d == nil {
		return nil
	}
	return &dramav1.DramaDetail{
		Drama:     dramaToProto(d.Drama),
		Episodes:  episodeViewsToProto(d.Episodes),
		TagIds:    d.TagIDs,
		StillUrls: d.StillURLs,
	}
}

func pageToProto(p *Page) *dramav1.Page {
	if p == nil {
		return nil
	}
	return &dramav1.Page{
		Items:    dramasToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

// ============ Proto → Model ============

// orderFieldFromProto: proto enum → Go string 常量。
// UNSPECIFIED / 未识别值默认走 release_date (最新发布优先, 最稳定的兜底排序)。
func orderFieldFromProto(o dramav1.OrderField) OrderField {
	switch o {
	case dramav1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case dramav1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case dramav1.OrderField_ORDER_FIELD_RATING:
		return OrderByRating
	case dramav1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case dramav1.OrderField_ORDER_FIELD_RELEASE_DATE:
		fallthrough
	default:
		return OrderByReleaseDate
	}
}

// ============ Helpers ============

// timestampOrNil: 零值时间返回 nil, 避免 0001-01-01 这种零值时间序列化成奇怪的负秒数。
func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
