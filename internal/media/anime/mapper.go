package anime

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// mapper.go: GORM model ↔ proto message 双向转换。
//
// 大部分转换是 model → proto (查询出库 → 返回 gRPC), proto → model 仅用于
// OrderField enum 反向映射 (无 create/update RPC, 不需要 proto Anime → model Anime)。
//
// 命名差异: Go 业务侧用 idiom (TitleCN / CoverURL / TagIDs),
// proto 生成代码用 protoc camelCase (TitleCn / CoverUrl / TagIds), 这里统一处理。

// ============ Model → Proto ============

func animeToProto(a *Anime) *animev1.Anime {
	if a == nil {
		return nil
	}
	return &animev1.Anime{
		Id:          a.ID,
		TitleCn:     a.TitleCN,
		TitleJp:     a.TitleJP,
		TitleEn:     a.TitleEN,
		Description: a.Description,
		CoverUrl:    a.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto 已 reserved, 是 service 内部实现细节)。
		AnimeType:     a.AnimeType,
		TotalEpisodes: a.TotalEpisodes,
		IsCompleted:   a.IsCompleted,
		Studio:        a.Studio,
		Director:      a.Director,
		ReleaseDate:   timestampOrNil(a.ReleaseDate),
		Season:        a.Season,
		ViewCount:     a.ViewCount,
		FavoriteCount: a.FavoriteCount,
		Rating:        a.Rating,
		CreatedAt:     timestampOrNil(shared.DatetimeUTC(a.CreatedAt)),
		UpdatedAt:     timestampOrNil(a.UpdatedAt),
	}
}

func animesToProto(items []*Anime) []*animev1.Anime {
	result := make([]*animev1.Anime, len(items))
	for i, a := range items {
		result[i] = animeToProto(a)
	}
	return result
}

func episodeToProto(e *Episode) *animev1.Episode {
	if e == nil {
		return nil
	}
	return &animev1.Episode{
		Id:         e.ID,
		AnimeId:    e.AnimeID,
		EpisodeNum: e.EpisodeNum,
		Title:      e.Title,
		CreatedAt:  timestampOrNil(shared.DatetimeUTC(e.CreatedAt)),
	}
}

func episodeViewToProto(ev *EpisodeView) *animev1.EpisodeView {
	if ev == nil {
		return nil
	}
	return &animev1.EpisodeView{
		Episode: episodeToProto(ev.Episode),
		Url:     ev.URL,
	}
}

func episodeViewsToProto(items []*EpisodeView) []*animev1.EpisodeView {
	result := make([]*animev1.EpisodeView, len(items))
	for i, ev := range items {
		result[i] = episodeViewToProto(ev)
	}
	return result
}

func animeDetailToProto(d *AnimeDetail) *animev1.AnimeDetail {
	if d == nil {
		return nil
	}
	return &animev1.AnimeDetail{
		Anime:    animeToProto(d.Anime),
		Episodes: episodeViewsToProto(d.Episodes),
		TagIds:   d.TagIDs,
	}
}

func pageToProto(p *Page) *animev1.Page {
	if p == nil {
		return nil
	}
	return &animev1.Page{
		Items:    animesToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

// ============ Proto → Model ============

// orderFieldFromProto: proto enum → Go string 常量。
// UNSPECIFIED / 未识别值默认走 release_date (最新发布优先, 最稳定的兜底排序)。
func orderFieldFromProto(o animev1.OrderField) OrderField {
	switch o {
	case animev1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case animev1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case animev1.OrderField_ORDER_FIELD_RATING:
		return OrderByRating
	case animev1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case animev1.OrderField_ORDER_FIELD_RELEASE_DATE:
		fallthrough
	default:
		return OrderByReleaseDate
	}
}

// ============ Helpers ============

// timestampOrNil: 零值时间返回 nil (proto 字段是 *Timestamp, nil 即 not set), 否则正常转换。
// 避免把 0001-01-01 这种零值时间序列化成奇怪的 -62135596800 秒数。
func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
