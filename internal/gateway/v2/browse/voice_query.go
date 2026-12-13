package browse

import (
	"context"
	"fmt"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 音声组合筛选 (/browse/voice/query 与 /browse/voice/filter-options)。
//
// ⭐ 筛、排、分页、部数、时长档边界都在 library (它向 media / history / favorite 取素材);
// 网关只做: 门禁 → 契约 ↔ proto 的形状翻译 → 向 media 取卡片拼进每一行 → 挂上叫法。⛔ 这里不写任何筛选规则。

// ---- 叫法 (界面上显示的字, 与筛选规则无关) ----

// voiceQueryOrderLabels 顺序的中文名。
var voiceQueryOrderLabels = map[api.VoiceQueryOrder]string{
	api.VoiceQueryOrderRandom:         "随机",
	api.VoiceQueryOrderAddedDesc:      "最近入库",
	api.VoiceQueryOrderDurationAsc:    "时长从短到长",
	api.VoiceQueryOrderMyRatingDesc:   "我的评分",
	api.VoiceQueryOrderLastPlayedDesc: "最近听过",
}

var voiceSeriesKindLabels = map[api.VoiceSeriesKind]string{
	api.VoiceSeriesKindSeries: "系列里的",
	api.VoiceSeriesKindSingle: "单篇",
}

var voiceListenStatusLabels = map[api.VoiceListenStatus]string{
	api.VoiceListenStatusUnplayed:   "没听过",
	api.VoiceListenStatusInProgress: "听了一半",
	api.VoiceListenStatusCompleted:  "听完",
}

var voiceRatingRangeLabels = map[api.VoiceRatingRange]string{
	api.VoiceRatingRangeStars5:   "5 星",
	api.VoiceRatingRangeStars4Up: "4 星以上",
	api.VoiceRatingRangeStars3Up: "3 星以上",
	api.VoiceRatingRangeUnrated:  "没打分",
}

// 条件名。标签 / 作者的名字与量词取 facetlabel (与作品页同一个叫法); 集数的量词按库取 shared.VoiceMeasureWord。
const (
	voiceSeriesKindGroupLabel   = "系列"
	voiceListenStatusGroupLabel = "状态"
	voiceRatingGroupLabel       = "评分"
	voiceDurationGroupLabel     = "时长"
	voiceFavoriteGroupLabel     = "收藏"
	voiceFavoriteOptionLabel    = "只看收藏"
)

// voiceDurationLabel 时长档的叫法, 由 library 给的边界格式化 (边界只在 library 一处):
// 没有下限 →「15 分钟以内」, 没有上限 →「1 小时以上」, 其余「15–30 分钟」(两端都是整小时时用小时)。
func voiceDurationLabel(minSec, maxSec int32) string {
	switch {
	case maxSec <= 0:
		return durationWord(minSec) + "以上"
	case minSec <= 0:
		return durationWord(maxSec) + "以内"
	case minSec%3600 == 0 && maxSec%3600 == 0:
		return fmt.Sprintf("%d–%d 小时", minSec/3600, maxSec/3600)
	}
	return fmt.Sprintf("%d–%d 分钟", minSec/60, maxSec/60)
}

func durationWord(sec int32) string {
	if sec%3600 == 0 {
		return fmt.Sprintf("%d 小时", sec/3600)
	}
	return fmt.Sprintf("%d 分钟", sec/60)
}

// ---- 契约 ↔ proto 的枚举对照 (纯形状翻译) ----

var voiceOrderToProto = map[api.VoiceQueryOrder]libraryv1.VoiceOrder{
	api.VoiceQueryOrderRandom:         libraryv1.VoiceOrder_VOICE_ORDER_RANDOM,
	api.VoiceQueryOrderAddedDesc:      libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC,
	api.VoiceQueryOrderDurationAsc:    libraryv1.VoiceOrder_VOICE_ORDER_DURATION_ASC,
	api.VoiceQueryOrderMyRatingDesc:   libraryv1.VoiceOrder_VOICE_ORDER_MY_RATING_DESC,
	api.VoiceQueryOrderLastPlayedDesc: libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC,
}

var voiceSeriesKindToProto = map[api.VoiceSeriesKind]libraryv1.VoiceSeriesKind{
	api.VoiceSeriesKindSeries: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_IN_SERIES,
	api.VoiceSeriesKindSingle: libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_SINGLE,
}

var voiceListenStatusToProto = map[api.VoiceListenStatus]libraryv1.VoiceListenStatus{
	api.VoiceListenStatusUnplayed:   libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED,
	api.VoiceListenStatusInProgress: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS,
	api.VoiceListenStatusCompleted:  libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_COMPLETED,
}

var voiceRatingRangeToProto = map[api.VoiceRatingRange]libraryv1.VoiceRatingRange{
	api.VoiceRatingRangeStars5:   libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_FIVE,
	api.VoiceRatingRangeStars4Up: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR,
	api.VoiceRatingRangeStars3Up: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_THREE,
	api.VoiceRatingRangeUnrated:  libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNRATED,
}

var voiceDurationRangeToProto = map[api.VoiceDurationRange]libraryv1.VoiceDurationRange{
	api.VoiceDurationRangeShort:    libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT,
	api.VoiceDurationRangeMedium:   libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM,
	api.VoiceDurationRangeLong:     libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_LONG,
	api.VoiceDurationRangeVeryLong: libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_VERY_LONG,
}

func invertEnum[K, V comparable](m map[K]V) map[V]K {
	out := make(map[V]K, len(m))
	for k, v := range m {
		out[v] = k
	}
	return out
}

var (
	voiceOrderFromProto         = invertEnum(voiceOrderToProto)
	voiceSeriesKindFromProto    = invertEnum(voiceSeriesKindToProto)
	voiceListenStatusFromProto  = invertEnum(voiceListenStatusToProto)
	voiceRatingRangeFromProto   = invertEnum(voiceRatingRangeToProto)
	voiceDurationRangeFromProto = invertEnum(voiceDurationRangeToProto)
)

// enumToProto 请求里的枚举: 不给 = 零值 (下游按「不加这个条件 / 默认顺序」); 不认识 → 400。
// ⚠️ 生成的路由不调 .Valid() (见 ListVoice 的说明), 所以不认识的值在这里挡。
func enumToProto[K ~string, V any](field string, v *K, m map[K]V) (V, error) {
	var zero V
	if v == nil {
		return zero, nil
	}
	p, ok := m[*v]
	if !ok {
		return zero, shared.BadRequest(fmt.Sprintf("%s 不认识: %q", field, *v))
	}
	return p, nil
}

// enumFromProto 下游给的枚举翻成契约; 不认识 = 两边版本不一致, 当内部错误 (⛔ 不吐一个契约里没有的值)。
func enumFromProto[K comparable, V any](field string, k K, m map[K]V) (V, error) {
	v, ok := m[k]
	if !ok {
		var zero V
		return zero, fmt.Errorf("library 返回了不认识的 %s: %v", field, k)
	}
	return v, nil
}

// voiceQueryRequestOf 请求体 → library 的请求 (只做形状翻译与契约层面的取值检查; 条件之间的规则在 library)。
func voiceQueryRequestOf(in *api.VoiceQueryInput) (*libraryv1.QueryVoicesRequest, error) {
	if !in.VoiceType.Valid() {
		return nil, shared.BadRequest(fmt.Sprintf("voiceType 必填, 可选 audio_drama / hanmai, 收到 %q", in.VoiceType))
	}
	f := &libraryv1.VoiceFilter{VoiceType: string(in.VoiceType), TagIds: deref(in.TagIds)}
	f.NoTags = in.NoTags != nil && *in.NoTags
	f.FavoritesOnly = in.FavoritesOnly != nil && *in.FavoritesOnly
	author, err := voiceAuthorOf(in.Author)
	if err != nil {
		return nil, err
	}
	f.Author = author
	if f.SeriesKind, err = enumToProto("seriesKind", in.SeriesKind, voiceSeriesKindToProto); err != nil {
		return nil, err
	}
	if f.ListenStatus, err = enumToProto("listenStatus", in.ListenStatus, voiceListenStatusToProto); err != nil {
		return nil, err
	}
	if f.Rating, err = enumToProto("rating", in.Rating, voiceRatingRangeToProto); err != nil {
		return nil, err
	}
	if f.Duration, err = enumToProto("duration", in.Duration, voiceDurationRangeToProto); err != nil {
		return nil, err
	}
	for _, d := range deref(in.Durations) {
		p, err := enumToProto("durations[]", &d, voiceDurationRangeToProto)
		if err != nil {
			return nil, err
		}
		f.Durations = append(f.Durations, p)
	}
	out := &libraryv1.QueryVoicesRequest{Filter: f, Seed: in.Seed}
	if out.Order, err = enumToProto("order", in.Order, voiceOrderToProto); err != nil {
		return nil, err
	}
	if in.Cursor != nil {
		out.Cursor = *in.Cursor
	}
	if in.Limit != nil {
		// 下游把 0 当「不给」(取默认), 所以 0 与负数在这里按契约 (minimum 1) 挡; 上限由下游校验
		if *in.Limit < 1 {
			return nil, shared.BadRequest(fmt.Sprintf("limit 应在 1–50 之间, 收到 %d", *in.Limit))
		}
		out.Limit = int32(*in.Limit)
	}
	return out, nil
}

// QueryVoice POST /api/v2/browse/voice/query —— 全部音声的组合筛选, 每一行带我的状态。
func (h *Handler) QueryVoice(ctx context.Context, req api.QueryVoiceRequestObject) (api.QueryVoiceResponseObject, error) {
	// ⛔ 门禁先于一切校验与取数 (与 /browse/voice 同一张判据表)。
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, shared.BadRequest("请求体必填")
	}
	pr, err := voiceQueryRequestOf(req.Body)
	if err != nil {
		return nil, err
	}
	r, err := h.lib.QueryVoices(ctx, client.NewMediaRequest(ctx, pr))
	if err != nil {
		return nil, err
	}
	m := r.Msg
	order, err := enumFromProto("order", m.GetOrder(), voiceOrderFromProto)
	if err != nil {
		return nil, err
	}
	items, err := h.voiceQueryItems(ctx, m.GetItems())
	if err != nil {
		return nil, err
	}
	page := api.VoiceQueryPage{Items: items, Total: int(m.GetTotal()), Order: order}
	if m.GetNextCursor() != "" {
		page.NextCursor = shared.OptStr(m.GetNextCursor())
	}
	if m.GetSeed() != "" {
		page.Seed = shared.OptStr(m.GetSeed())
	}
	return api.QueryVoice200JSONResponse(page), nil
}

// voiceQueryItems 按 library 给的顺序拼每一行: 卡片向 media 一次取齐, 我的状态原样翻译。
// 两次读之间被删掉的那集取不到卡片, 跳过 (与随机播放同一处理, ⛔ 不出没有卡片的行)。
func (h *Handler) voiceQueryItems(ctx context.Context, rows []*libraryv1.VoiceItem) ([]api.VoiceQueryItem, error) {
	ids := make([]int64, 0, len(rows))
	for _, it := range rows {
		ids = append(ids, it.GetMediaId())
	}
	cards, err := h.voiceCards(ctx, ids)
	if err != nil {
		return nil, err
	}
	return voiceQueryItemsOf(rows, cards), nil
}

// voiceCards 一批音声的卡片 (一次 ListByIDs; 重复的 id 只问一次)。取不到的 (已删) 不在结果里。
func (h *Handler) voiceCards(ctx context.Context, ids []int64) (map[int64]api.MediaCard, error) {
	cards := map[int64]api.MediaCard{}
	uniq := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return cards, nil
	}
	resp, err := h.media.Voice.ListByIDs(ctx, client.NewMediaRequest(ctx, &voicev1.ListByIDsRequest{Ids: uniq}))
	if err != nil {
		return nil, err
	}
	for _, c := range shared.CardsFromVoice(resp.Msg.GetItems()) {
		cards[c.MediaId] = c
	}
	return cards, nil
}

// voiceQueryItemsOf 按顺序拼行; 没有卡片的跳过。
func voiceQueryItemsOf(rows []*libraryv1.VoiceItem, cards map[int64]api.MediaCard) []api.VoiceQueryItem {
	out := make([]api.VoiceQueryItem, 0, len(rows))
	for _, it := range rows {
		if item, ok := voiceQueryItemOf(it, cards); ok {
			out = append(out, item)
		}
	}
	return out
}

// voiceQueryItemOf 一行 = 卡片 + 我的状态 (原样翻译); 没有卡片时 ok=false。
func voiceQueryItemOf(it *libraryv1.VoiceItem, cards map[int64]api.MediaCard) (api.VoiceQueryItem, bool) {
	card, ok := cards[it.GetMediaId()]
	if !ok {
		return api.VoiceQueryItem{}, false
	}
	item := api.VoiceQueryItem{Card: card, IsFavorited: it.GetFavorited()}
	if it.GetProgress() != nil {
		item.MyProgress = shared.EpisodeProgressOf(it.GetProgress())
	}
	if s := int(it.GetMyRating()); s > 0 {
		item.MyRating = &s
	}
	return item, true
}

// GetVoiceFilterOptions GET /api/v2/browse/voice/filter-options —— 组合筛选的筛选项。
// 部数、顺序、时长档边界来自 library; 标签名经 tag 服务解析 (取不到整个报错, ⛔ 不给一排没有名字的标签); 叫法在本文件与 facetlabel。
func (h *Handler) GetVoiceFilterOptions(ctx context.Context, req api.GetVoiceFilterOptionsRequestObject) (api.GetVoiceFilterOptionsResponseObject, error) {
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	vt := req.Params.VoiceType
	if !vt.Valid() {
		return nil, shared.BadRequest(fmt.Sprintf("voiceType 必填, 可选 audio_drama / hanmai, 收到 %q", vt))
	}
	r, err := h.lib.GetVoiceFilterOptions(ctx, client.NewMediaRequest(ctx, &libraryv1.GetVoiceFilterOptionsRequest{VoiceType: string(vt)}))
	if err != nil {
		return nil, err
	}
	m := r.Msg
	ids := make([]int64, 0, len(m.GetTags()))
	for _, t := range m.GetTags() {
		ids = append(ids, t.GetTagId())
	}
	names, err := h.tagNamesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out, err := voiceFilterOptionsOf(vt, m, names)
	if err != nil {
		return nil, err
	}
	return api.GetVoiceFilterOptions200JSONResponse(out), nil
}

// voiceFilterOptionsOf library 的筛选项 → 契约, 挂上叫法 (纯函数)。
func voiceFilterOptionsOf(vt api.VoiceType, m *libraryv1.GetVoiceFilterOptionsResponse, tagNames map[int64]string) (api.VoiceFilterOptions, error) {
	tagLabel := shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldTag)
	out := api.VoiceFilterOptions{
		VoiceType:        vt,
		Total:            int(m.GetTotal()),
		CountMeasureWord: shared.VoiceMeasureWord(vt),
		Tags: api.VoiceTagChoices{
			Label: tagLabel, MeasureWord: shared.FacetMeasureWord(api.MediaTypeVoice, api.FacetFieldTag),
			Items:    []api.VoiceTagOption{},
			Untagged: api.VoiceUntaggedOption{Label: "没有" + tagLabel, Count: int(m.GetUntaggedCount())},
		},
		Authors: api.VoiceAuthorChoices{
			Label:       shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldAuthor),
			MeasureWord: shared.FacetMeasureWord(api.MediaTypeVoice, api.FacetFieldAuthor),
			Items:       []api.VoiceAuthorOption{},
		},
		SeriesKinds:    api.VoiceSeriesKindChoices{Label: voiceSeriesKindGroupLabel, Items: []api.VoiceSeriesKindOption{}},
		ListenStatuses: api.VoiceListenStatusChoices{Label: voiceListenStatusGroupLabel, Items: []api.VoiceListenStatusOption{}},
		Ratings:        api.VoiceRatingChoices{Label: voiceRatingGroupLabel, Items: []api.VoiceRatingRangeOption{}},
		Durations:      api.VoiceDurationChoices{Label: voiceDurationGroupLabel, Items: []api.VoiceDurationRangeOption{}},
		Favorites:      api.VoiceFavoriteChoice{Label: voiceFavoriteGroupLabel, OptionLabel: voiceFavoriteOptionLabel, Count: int(m.GetFavoriteCount())},
	}
	for _, o := range m.GetOrders() {
		k, err := enumFromProto("order", o, voiceOrderFromProto)
		if err != nil {
			return api.VoiceFilterOptions{}, err
		}
		out.Orders = append(out.Orders, api.VoiceOrderOption{Key: k, Label: voiceQueryOrderLabels[k]})
	}
	for _, t := range m.GetTags() {
		out.Tags.Items = append(out.Tags.Items, api.VoiceTagOption{Id: t.GetTagId(), Name: tagNames[t.GetTagId()], Count: int(t.GetCount())})
	}
	for _, a := range m.GetAuthors() {
		out.Authors.Items = append(out.Authors.Items, api.VoiceAuthorOption{Name: a.GetName(), Count: int(a.GetCount())})
	}
	for _, x := range m.GetSeriesKinds() {
		k, err := enumFromProto("series_kind", x.GetKind(), voiceSeriesKindFromProto)
		if err != nil {
			return api.VoiceFilterOptions{}, err
		}
		out.SeriesKinds.Items = append(out.SeriesKinds.Items, api.VoiceSeriesKindOption{Key: k, Label: voiceSeriesKindLabels[k], Count: int(x.GetCount())})
	}
	for _, x := range m.GetListenStatuses() {
		k, err := enumFromProto("listen_status", x.GetStatus(), voiceListenStatusFromProto)
		if err != nil {
			return api.VoiceFilterOptions{}, err
		}
		out.ListenStatuses.Items = append(out.ListenStatuses.Items, api.VoiceListenStatusOption{Key: k, Label: voiceListenStatusLabels[k], Count: int(x.GetCount())})
	}
	for _, x := range m.GetRatings() {
		k, err := enumFromProto("rating", x.GetRange(), voiceRatingRangeFromProto)
		if err != nil {
			return api.VoiceFilterOptions{}, err
		}
		out.Ratings.Items = append(out.Ratings.Items, api.VoiceRatingRangeOption{Key: k, Label: voiceRatingRangeLabels[k], Count: int(x.GetCount())})
	}
	for _, x := range m.GetDurations() {
		k, err := enumFromProto("duration", x.GetRange(), voiceDurationRangeFromProto)
		if err != nil {
			return api.VoiceFilterOptions{}, err
		}
		d := api.VoiceDurationRangeOption{Key: k, Label: voiceDurationLabel(x.GetMinSeconds(), x.GetMaxSeconds()),
			MinSeconds: int(x.GetMinSeconds()), Count: int(x.GetCount())}
		if x.GetMaxSeconds() > 0 {
			d.MaxSeconds = shared.OptInt(x.GetMaxSeconds())
		}
		out.Durations.Items = append(out.Durations.Items, d)
	}
	return out, nil
}
