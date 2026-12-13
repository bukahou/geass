package browse

import (
	"context"
	"errors"

	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// seriesQueryScope 系列合并列表在查询摘要里的名字。⚠️ 含「/」, 不会与任何类型名 (/query 的 scope) 撞上。
const seriesQueryScope = "uraanime/series-query"

// errEmptySeriesItem 下游给了既不是系列也不是单卷的一项 (契约要求恰好一个)。
var errEmptySeriesItem = errors.New("系列合并列表: 下游返回了空的一项")

// QueryUraanimeSeries POST /api/v2/browse/uraanime/series-query —— 里番的组合筛选, 结果按系列合并。
//
// ⭐ 请求体与 /browse/{mediaType}/query 同一个 (同一张能力表、同一套校验); 合并规则 (系列门槛、命中、位置、
// 卷内顺序、卡片上的数) 全在下游 uraanime.ListSeriesByFilter, 网关只做校验、转发与形状翻译。
// ⛔ 游标的查询摘要带端点名 (seriesQueryScope): 与 /query 的游标互不通用。
func (h *Handler) QueryUraanimeSeries(ctx context.Context, req api.QueryUraanimeSeriesRequestObject) (api.QueryUraanimeSeriesResponseObject, error) {
	in := req.Body
	if in == nil {
		in = &api.BrowseQueryInput{}
	}
	f, pg, err := filteredParams(ctx, api.MediaTypeUraanime, seriesQueryScope, in)
	if err != nil {
		return nil, err
	}
	r, err := h.media.UraAnime.ListSeriesByFilter(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListSeriesByFilterRequest{
		Filter: f, Page: pg.Page, PageSize: pg.PageSize}))
	if err != nil {
		return nil, err
	}
	items, err := seriesEntriesOf(r.Msg.GetItems())
	if err != nil {
		return nil, err
	}
	m := r.Msg
	return api.QueryUraanimeSeries200JSONResponse{
		Items:       items,
		NextCursor:  pg.NextCursor(len(items)),
		SeriesTotal: int(m.GetSeriesTotal()),
		SingleTotal: int(m.GetSingleTotal()),
		Total:       int(m.GetSeriesTotal()) + int(m.GetSingleTotal()),
	}, nil
}

// seriesEntriesOf 下游的项 → 契约的项 (系列或单卷卡片, 恰好一个)。空的一项返回错误, ⛔ 不静默丢掉 (丢了这一页就短一截)。
func seriesEntriesOf(xs []*uraanimev1.SeriesListItem) ([]api.UraanimeSeriesEntry, error) {
	out := make([]api.UraanimeSeriesEntry, 0, len(xs))
	for _, x := range xs {
		switch {
		case x.GetSeries() != nil:
			out = append(out, api.UraanimeSeriesEntry{Series: seriesCardOf(x.GetSeries())})
		case x.GetSingle() != nil:
			card := shared.CardFromUraAnime(x.GetSingle())
			out = append(out, api.UraanimeSeriesEntry{Card: &card})
		default:
			return nil, errEmptySeriesItem
		}
	}
	return out, nil
}

// seriesCardOf 一个系列 (封面已是下游拼好的完整 URL; 0 / 空串 = 不知道, 契约里省略)。
func seriesCardOf(s *uraanimev1.SeriesCard) *api.UraanimeSeriesCard {
	return &api.UraanimeSeriesCard{
		Series:            s.GetSeries(),
		VolumeCount:       int(s.GetVolumeCount()),
		MatchedCount:      int(s.GetMatchedCount()),
		CoverUrls:         append([]string{}, s.GetCoverUrls()...),
		Maker:             shared.OptStr(s.GetMaker()),
		LatestReleaseDate: shared.DateOf(s.GetLatestReleaseDate()),
		FirstYear:         shared.OptInt(s.GetFirstYear()),
		LastYear:          shared.OptInt(s.GetLastYear()),
		FirstVolumeId:     s.GetFirstVolumeId(),
	}
}
