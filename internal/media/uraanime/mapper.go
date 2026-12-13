package uraanime

import (
	"regexp"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	"github.com/bukahou/geass/internal/media/shared"
)

// mapper.go: GORM model ↔ proto message 双向转换。

// brTag 匹配 <br> / <br/> / <br /> (大小写不敏感)。
var brTag = regexp.MustCompile(`(?i)<br\s*/?>`)

// plainDescription 把简介里的 <br> 换成换行。
//
// ⚠️ 2026-10-10 实测: dev 库 ura_anime 298 部中 121 部的简介含字面 <br> (FANZA 抓取带进来的),
// 其余表都没有, 也没有别的 HTML 标签。用户裁定【输出时转换】而不是清洗数据库:
// 不用写生产库, 以后 skill 再抓进来带 <br> 的也照样被兜住。
func plainDescription(s string) string {
	if s == "" {
		return s
	}
	return brTag.ReplaceAllString(s, "\n")
}

func uraAnimeToProto(u *UraAnime) *uraanimev1.UraAnime {
	if u == nil {
		return nil
	}
	return &uraanimev1.UraAnime{
		Id:          u.ID,
		TitleJp:     u.TitleJP,
		Description: plainDescription(u.Description),
		CoverUrl:    u.CoverURL,
		// mediaFolder / mediaFormat 故意不传 (proto reserved 5, 6)。
		Series:        u.Series,
		Maker:         u.Maker,
		ReleaseDate:   timestampOrNil(u.ReleaseDate),
		Duration:      u.Duration,
		ViewCount:     u.ViewCount,
		FavoriteCount: u.FavoriteCount,
		CreatedAt:     timestampOrNil(shared.DatetimeUTC(u.CreatedAt)),
		UpdatedAt:     timestampOrNil(u.UpdatedAt),
		Resolution:    u.Resolution,
		Volume:        u.Volume,
		Label:         u.Label,
		BackdropUrl:   u.BackdropURL,
	}
}

func uraAnimesToProto(items []*UraAnime) []*uraanimev1.UraAnime {
	result := make([]*uraanimev1.UraAnime, len(items))
	for i, u := range items {
		result[i] = uraAnimeToProto(u)
	}
	return result
}

func uraAnimeDetailToProto(d *UraAnimeDetail) *uraanimev1.UraAnimeDetail {
	if d == nil {
		return nil
	}
	return &uraanimev1.UraAnimeDetail{
		UraAnime:  uraAnimeToProto(d.UraAnime),
		Url:       d.URL,
		TagIds:    d.TagIDs,
		StillUrls: d.StillURLs,
	}
}

func pageToProto(p *Page) *uraanimev1.Page {
	if p == nil {
		return nil
	}
	return &uraanimev1.Page{
		Items:    uraAnimesToProto(p.Items),
		Total:    p.Total,
		Page:     int32(p.Page),
		PageSize: int32(p.PageSize),
	}
}

func orderFieldFromProto(o uraanimev1.OrderField) OrderField {
	switch o {
	case uraanimev1.OrderField_ORDER_FIELD_FAVORITE_COUNT:
		return OrderByFavoriteCount
	case uraanimev1.OrderField_ORDER_FIELD_VIEW_COUNT:
		return OrderByViewCount
	case uraanimev1.OrderField_ORDER_FIELD_CREATED_AT:
		return OrderByCreatedAt
	case uraanimev1.OrderField_ORDER_FIELD_RELEASE_DATE:
		fallthrough
	default:
		return OrderByReleaseDate
	}
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

// seriesPageToProto 系列合并列表的一页 → proto (每一项是 oneof: 系列或单卷)。
func seriesPageToProto(p *SeriesPage) *uraanimev1.ListSeriesByFilterResponse {
	out := &uraanimev1.ListSeriesByFilterResponse{
		Items:       make([]*uraanimev1.SeriesListItem, 0, len(p.Items)),
		SeriesTotal: int32(p.SeriesTotal),
		SingleTotal: int32(p.SingleTotal),
	}
	for _, it := range p.Items {
		if c := it.Series; c != nil {
			out.Items = append(out.Items, &uraanimev1.SeriesListItem{Item: &uraanimev1.SeriesListItem_Series{Series: &uraanimev1.SeriesCard{
				Series: c.Series, VolumeCount: int32(c.VolumeCount), MatchedCount: int32(c.MatchedCount),
				CoverUrls: c.CoverURLs, Maker: c.Maker, LatestReleaseDate: timestampOrNil(c.LatestRelease),
				FirstYear: int32(c.FirstYear), LastYear: int32(c.LastYear), FirstVolumeId: c.FirstVolumeID,
			}}})
			continue
		}
		out.Items = append(out.Items, &uraanimev1.SeriesListItem{Item: &uraanimev1.SeriesListItem_Single{Single: uraAnimeToProto(it.Single)}})
	}
	return out
}
