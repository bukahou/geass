package browse

import (
	"context"
	"fmt"
	"math"

	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	facetv1 "github.com/bukahou/geass/gen/media/facet/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// fetchYearCounts 各发行年份的作品数 (年份升序) —— 静态路由表, 每个类型一条固定的 ListReleaseYearCounts;
// 不支持的类型 400。片库目录的两张年份柱图 (library_years.go) 用它。⛔ 不在这里判门禁 (调用方先判)。
func (h *Handler) fetchYearCounts(ctx context.Context, mt api.MediaType) ([]releaseYearCount, error) {
	m := h.media
	//mediatype:except album song clip voice -- 音乐与音声没有年份统计, clip 的发行日不可靠
	switch mt {
	case api.MediaTypeAnime:
		r, err := m.Anime.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &animev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeMovie:
		r, err := m.Movie.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &moviev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeDrama:
		r, err := m.Drama.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &dramav1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeAv:
		r, err := m.Av.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &avv1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeUraanime:
		r, err := m.UraAnime.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &uraanimev1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	case api.MediaTypeThreed:
		r, err := m.Threed.ListReleaseYearCounts(ctx, client.NewMediaRequest(ctx, &threedv1.ListReleaseYearCountsRequest{}))
		if err != nil {
			return nil, err
		}
		return yearCountsOf(r.Msg.GetItems()), nil
	}
	return nil, shared.BadRequest(fmt.Sprintf("%s 不支持按年份统计 (目前只有 anime / movie / drama / av / uraanime / threed)", mt))
}

// releaseYearCount 某一发行年份的作品数 —— 年份柱图 (library_years.go) 的原料, 不直接出现在响应里。
type releaseYearCount struct {
	Year  int
	Count int
}

// yearCount 是三个下游各自的 YearCount 共有的读法 (同结构、不同 Go 类型)。
type yearCount interface {
	GetYear() int32
	GetCount() int32
}

func yearCountsOf[T yearCount](items []T) []releaseYearCount {
	out := make([]releaseYearCount, 0, len(items))
	for _, x := range items {
		out = append(out, releaseYearCount{Year: int(x.GetYear()), Count: int(x.GetCount())})
	}
	return out
}

// 契约: top-facets 的 limit 缺省 8, 最大 200 (超过按 200, 不报错); 更多的取值按 cursor 翻页 (目录视图要全部)。
const (
	topFacetsDefault = 8
	topFacetsMax     = 200
)

// ListTopFacetValues GET /api/v2/browse/{mediaType}/top-facets?field=&order= —— 某个维度的取值 + 作品数 (带配图)。
//
// ⭐ 支持的组合: anime + studio, 以及 privateFacetDims / publicFacetDims 表里的组合 (topFacetDim); 其余 400。
// 每个组合也必须是 by-facet 支持的 (图块点进去要能跳) —— 测试逐个核对 shared.FacetSupported。
// 计数、挑图、系列的最新三卷与年份跨度、最新日期与排序都在下游 (ListFacetStats), 规则见 media/shared.AggregateFacetStats;
// anime 的工作室按 LIKE 包含计 (与 by-facet 的 ListByStudio 同口径), 排序在它的 SQL 里。
// ⭐ 各类型的下游用同一份匹配规则做计数与 ListBy<维度> —— 图块上的数字等于点进去的总数。
// 网关只做门禁、参数校验、分页与形状翻译; 可选的顺序与叫法查 facetOrders。
func (h *Handler) ListTopFacetValues(ctx context.Context, req api.ListTopFacetValuesRequestObject) (api.ListTopFacetValuesResponseObject, error) {
	mt, field := req.MediaType, req.Params.Field
	if err := shared.RequireAdult(ctx, mt); err != nil {
		return nil, err
	}
	voiceType, err := topFacetVoiceType(mt, field, req.Params.VoiceType)
	if err != nil {
		return nil, err
	}
	order, err := facetOrderOf(req.Params.Order)
	if err != nil {
		return nil, err
	}
	limit := int(shared.ClampLimit(req.Params.Limit, topFacetsDefault, topFacetsMax))
	cursors := topFacetCursors(mt, field, voiceType, order)
	offset := 0
	if req.Params.Cursor != nil {
		if offset, err = cursors.decode(*req.Params.Cursor); err != nil {
			return nil, err
		}
	}
	// ⭐ 翻页: 下游按这个顺序 (全序) 给前 N 个 —— 取到这一页末尾再多一个, 多出来的那个说明还有下一页。
	// 下游本来就把全部作品读进内存再聚合 (limit 只是截断), 所以不必为 offset 改下游的契约。
	items, err := h.facetValues(ctx, mt, field, int32(offset+limit+1), voiceType, order.proto)
	if err != nil {
		return nil, err
	}
	page, nextOffset := pageOfFacetValues(items, offset, limit)
	measure := shared.WorkMeasureWord(mt, api.VoiceType(voiceType))
	return api.ListTopFacetValues200JSONResponse{Items: page, Orders: facetOrderOptions(measure), MeasureWord: measure,
		NextCursor: shared.OptStr(cursors.encode(nextOffset))}, nil
}

// facetOrder top-facets 的一种顺序: 契约里的名字、叫法 (按这一类的量词)、交给下游的顺序。
type facetOrder struct {
	key   api.FacetOrder
	label func(measureWord string) string
	proto facetv1.FacetOrder
}

// facetOrders top-facets 可选的顺序 (显示顺序, 第一个是默认 = 不带 order 时)。
// ⭐ 响应里的 orders 清单、参数校验、交给下游的顺序都查这一张表; 顺序的定义 (怎么排) 在下游 (facet.v1.FacetOrder)。
// 默认顺序的叫法跟着量词走 (shared.WorkMeasureWord): 「部数最多」/ 音声「集数最多」/ 喊麦「首数最多」。
var facetOrders = []facetOrder{
	{key: api.FacetOrderCount, label: func(mw string) string { return mw + "数最多" }, proto: facetv1.FacetOrder_FACET_ORDER_COUNT},
	{key: api.FacetOrderLatest, label: func(string) string { return "最近更新" }, proto: facetv1.FacetOrder_FACET_ORDER_LATEST},
}

// facetOrderOf 参数 → 顺序; 不带 = 默认 (表里第一个), 表外的值 400 (生成代码不校验枚举, ⛔ 不当成默认)。
func facetOrderOf(o *api.FacetOrder) (facetOrder, error) {
	if o == nil {
		return facetOrders[0], nil
	}
	for _, x := range facetOrders {
		if x.key == *o {
			return x, nil
		}
	}
	return facetOrder{}, shared.BadRequest(fmt.Sprintf("order 不认识: %q (可选 count / latest)", *o))
}

// facetOrderOptions 响应里的顺序清单 (每次新建, 调用方改了也不影响表); measureWord = 这一类 (库) 的作品量词。
func facetOrderOptions(measureWord string) []api.FacetOrderOption {
	out := make([]api.FacetOrderOption, 0, len(facetOrders))
	for _, o := range facetOrders {
		out = append(out, api.FacetOrderOption{Key: o.key, Label: o.label(measureWord)})
	}
	return out
}

// topFacetCursor 一次 top-facets 请求的游标编解码。
//
// 默认顺序沿用不带摘要的 offset 游标 (已发出去的游标照常可用, 解不开的从头开始);
// 其余顺序的游标带上 (类型, 维度, voiceType, 顺序) 的摘要, 拿到别的顺序 / 维度上用 → 400 (见 shared.DecodeScopedOffsetCursor)。
type topFacetCursor struct {
	scope string // 空串 = 默认顺序
}

func topFacetCursors(mt api.MediaType, field api.FacetField, voiceType string, order facetOrder) topFacetCursor {
	if order.key == facetOrders[0].key {
		return topFacetCursor{}
	}
	return topFacetCursor{scope: fmt.Sprintf("top-facets|%s|%s|%s|%s", mt, field, voiceType, order.key)}
}

func (c topFacetCursor) decode(cursor string) (int, error) {
	if c.scope == "" {
		return shared.DecodeUnscopedOffsetCursor(cursor)
	}
	return shared.DecodeScopedOffsetCursor(cursor, c.scope)
}

// encode offset<=0 (没有下一页) 返回空串。
func (c topFacetCursor) encode(offset int) string {
	if c.scope == "" {
		return shared.EncodeOffsetCursor(offset)
	}
	return shared.EncodeScopedOffsetCursor(offset, c.scope)
}

// facetValues 某一类某个维度的取值, 按 order (下游定义的全序) 取前 fetch 个。
// ⭐ top-facets 的每一页与筛选项的取值个数 (facetValueCount) 都经这里 —— 同一个下游调用, 列表与个数是同一个事实。
// 不支持的组合 400。
func (h *Handler) facetValues(ctx context.Context, mt api.MediaType, field api.FacetField, fetch int32, voiceType string, order facetv1.FacetOrder) ([]api.FacetValueCount, error) {
	if mt == api.MediaTypeAnime && field == api.FacetFieldStudio {
		r, err := h.media.Anime.ListTopStudios(ctx, client.NewMediaRequest(ctx, &animev1.ListTopStudiosRequest{Limit: fetch, Order: order}))
		if err != nil {
			return nil, err
		}
		return facetValueCountsOf(r.Msg.GetItems(), (*animev1.StudioCount).GetStudio), nil
	}
	dim, ok := topFacetDim(mt, field)
	if !ok {
		return nil, shared.BadRequest(fmt.Sprintf("不支持的排名维度: %s 没有 %s", mt, field))
	}
	stats, err := h.listFacetStats(ctx, mt, dim, "", fetch, voiceType, order)
	if err != nil {
		return nil, err
	}
	items := make([]api.FacetValueCount, 0, len(stats))
	for _, s := range stats {
		items = append(items, facetValueCountOf(s))
	}
	return items, nil
}

// allFacetValues 要全部取值时给下游的条数。下游的 ListFacetStats 把 <=0 当全部, 而 anime 的 ListTopStudios
// 把 <=0 当 8 —— 两边统一给上限值, 都是「全部」。
const allFacetValues = math.MaxInt32

// facetValueCount 某一类某个维度一共有几个取值 = top-facets 按 nextCursor 一页页取完的条数 (不分 voiceType)。
// 取的是与 top-facets 同一个下游调用的全部取值再数条数, ⛔ 不另写一套计数。
func (h *Handler) facetValueCount(ctx context.Context, mt api.MediaType, field api.FacetField) (int, error) {
	items, err := h.facetValues(ctx, mt, field, allFacetValues, "", facetv1.FacetOrder_FACET_ORDER_COUNT)
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

// topFacetVoiceType 排名的 voiceType 参数: 只有 voice + author 认 (计数只算这一类), 不传 = 空串 = 全部。
// ⛔ 其余组合带了 → 400, 不当作没带: 那样返回的是不分类的计数, 客户端看不出筛选没生效 (与 by-facet 的 tag / albumGroup 同一约定)。
func topFacetVoiceType(mt api.MediaType, field api.FacetField, vt *api.VoiceType) (string, error) {
	if vt == nil {
		return "", nil
	}
	if mt != api.MediaTypeVoice || field != api.FacetFieldAuthor {
		return "", shared.BadRequest("voiceType 只支持 mediaType=voice 且 field=author")
	}
	return string(*vt), nil
}

// pageOfFacetValues 从下游给的前 offset+limit+1 个里切出这一页; 还有剩余时给下一页的 offset (没有 = 0)。
func pageOfFacetValues(items []api.FacetValueCount, offset, limit int) ([]api.FacetValueCount, int) {
	if offset >= len(items) {
		return []api.FacetValueCount{}, 0
	}
	end := offset + limit
	if end >= len(items) {
		return items[offset:], 0
	}
	return items[offset:end], end
}

// facetValueCount 是下游 StudioCount 的读法。
type facetValueCount interface {
	GetCount() int32
	GetImageUrl() string
	GetLatestAt() *timestamppb.Timestamp
}

func facetValueCountsOf[T facetValueCount](items []T, value func(T) string) []api.FacetValueCount {
	out := make([]api.FacetValueCount, 0, len(items))
	for _, x := range items {
		out = append(out, api.FacetValueCount{Value: value(x), Count: int(x.GetCount()), ImageUrl: shared.OptStr(x.GetImageUrl()), LatestDate: shared.DateOf(x.GetLatestAt())})
	}
	return out
}
