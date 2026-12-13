package browse

import (
	"context"
	"fmt"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 音声页 (/browse/voice/home)。
//
// ⭐ 挑哪几集、数字、栏目有哪些、各自的条件都在 library; 网关只做: 门禁 → 参数形状 → 向 media 取卡片、向 tag 取名字 →
// proto ↔ 契约的形状翻译 → 挂上叫法 (标题、眉题、量词)。⛔ 这里不写任何挑选或计数规则。

// ---- 叫法 ----

const (
	voiceTodayTitle        = "今天的一批"
	voiceContinueTitle     = "接着听"
	voiceEntryAllLabel     = "全部"
	voiceEntryHighLabel    = "高分"
	voiceShelfRatedTitle   = "你打过高分的"
	voiceShelfSeriesTitle  = "没听完的系列"
	voiceShelfTitleJoiner  = " · "
	voiceReasonRatedFormat = "你打过 %d 星"
)

// voiceTodayReasonLabels 「为什么选它」的眉题 (rated 带星数, 见 voiceReasonLabel)。
var voiceTodayReasonLabels = map[api.VoiceTodayReason]string{
	api.VoiceTodayReasonUnplayed:    "没听过",
	api.VoiceTodayReasonPlayedToday: "今天听过",
	api.VoiceTodayReasonUnfinished:  "上次没听完",
	api.VoiceTodayReasonHeardBefore: "以前听过",
}

func voiceReasonLabel(r api.VoiceTodayReason, stars int32) string {
	if r == api.VoiceTodayReasonRated {
		return fmt.Sprintf(voiceReasonRatedFormat, stars)
	}
	return voiceTodayReasonLabels[r]
}

// voiceEntryNaming 入口条各格的名字与量词: 按集数的格用这个库的量词 (shared.VoiceMeasureWord, 与今天的一批同一来源),
// 维度格取 facetlabel (与作品页、筛选条同一个叫法)。
func voiceEntryNaming(vt api.VoiceType, k api.VoiceHomeEntryKey) (label, measure string) {
	switch k {
	case api.VoiceHomeEntryKeyAll:
		return voiceEntryAllLabel, shared.VoiceMeasureWord(vt)
	case api.VoiceHomeEntryKeyUnplayed:
		return voiceListenStatusLabels[api.VoiceListenStatusUnplayed], shared.VoiceMeasureWord(vt)
	case api.VoiceHomeEntryKeyFavorites:
		return voiceFavoriteGroupLabel, shared.VoiceMeasureWord(vt)
	case api.VoiceHomeEntryKeyHighlyRated:
		return voiceEntryHighLabel, shared.VoiceMeasureWord(vt)
	case api.VoiceHomeEntryKeySeries:
		return shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldSeries), shared.FacetMeasureWord(api.MediaTypeVoice, api.FacetFieldSeries)
	case api.VoiceHomeEntryKeyAuthors:
		return shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldAuthor), shared.FacetMeasureWord(api.MediaTypeVoice, api.FacetFieldAuthor)
	case api.VoiceHomeEntryKeyTags:
		return shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldTag), shared.FacetMeasureWord(api.MediaTypeVoice, api.FacetFieldTag)
	}
	return "", ""
}

// ---- proto ↔ 契约的枚举对照 ----

var voiceTodayReasonFromProto = map[libraryv1.VoiceTodayReason]api.VoiceTodayReason{
	libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNPLAYED:     api.VoiceTodayReasonUnplayed,
	libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_PLAYED_TODAY: api.VoiceTodayReasonPlayedToday,
	libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_RATED:        api.VoiceTodayReasonRated,
	libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNFINISHED:   api.VoiceTodayReasonUnfinished,
	libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_HEARD_BEFORE: api.VoiceTodayReasonHeardBefore,
}

var voiceHomeEntryKeyFromProto = map[libraryv1.VoiceHomeEntryKey]api.VoiceHomeEntryKey{
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_ALL:          api.VoiceHomeEntryKeyAll,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_UNPLAYED:     api.VoiceHomeEntryKeyUnplayed,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_FAVORITES:    api.VoiceHomeEntryKeyFavorites,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_HIGHLY_RATED: api.VoiceHomeEntryKeyHighlyRated,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_SERIES:       api.VoiceHomeEntryKeySeries,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_AUTHORS:      api.VoiceHomeEntryKeyAuthors,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS:         api.VoiceHomeEntryKeyTags,
}

var voiceHomeTargetKindFromProto = map[libraryv1.VoiceHomeTargetKind]api.VoiceHomeTargetKind{
	libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY:       api.VoiceHomeTargetKindQuery,
	libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_PICKER:      api.VoiceHomeTargetKindPicker,
	libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_SERIES_LIST: api.VoiceHomeTargetKindSeriesList,
}

var voiceHomePickerFromProto = map[libraryv1.VoiceHomePicker]api.VoiceHomePicker{
	libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_AUTHOR: api.VoiceHomePickerAuthor,
	libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_TAG:    api.VoiceHomePickerTag,
}

var voiceHomeShelfKindFromProto = map[libraryv1.VoiceHomeShelfKind]api.VoiceHomeShelfKind{
	libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNPLAYED_SHORT:    api.VoiceHomeShelfKindUnplayedShort,
	libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_HIGHLY_RATED:      api.VoiceHomeShelfKindHighlyRated,
	libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNFINISHED_SERIES: api.VoiceHomeShelfKindUnfinishedSeries,
	libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG:               api.VoiceHomeShelfKindTag,
	libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_AUTHOR:            api.VoiceHomeShelfKindAuthor,
}

// voiceHomeMaxBatch 契约里 batch 的上限 (与 library 的 todayMaxBatch 相同; 超了在这里按契约挡, library 也会挡)。
const voiceHomeMaxBatch = 999

// GetVoiceHome GET /api/v2/browse/voice/home —— 音声页一次给全。
func (h *Handler) GetVoiceHome(ctx context.Context, req api.GetVoiceHomeRequestObject) (api.GetVoiceHomeResponseObject, error) {
	// ⛔ 门禁先于一切校验与取数 (与 /browse/voice 同一张判据表)。
	if err := shared.RequireAdult(ctx, api.MediaTypeVoice); err != nil {
		return nil, err
	}
	p := req.Params
	if !p.VoiceType.Valid() {
		return nil, shared.BadRequest(fmt.Sprintf("voiceType 必填, 可选 audio_drama / hanmai, 收到 %q", p.VoiceType))
	}
	lr := &libraryv1.GetVoiceHomeRequest{VoiceType: string(p.VoiceType), Seed: p.Seed}
	if p.TimeZone != nil {
		if *p.TimeZone == "" {
			return nil, shared.BadRequest("timeZone 给了就不能为空 (IANA 时区名, 如 Asia/Tokyo)")
		}
		lr.TimeZone = *p.TimeZone
	}
	if p.Batch != nil {
		if *p.Batch < 0 || *p.Batch > voiceHomeMaxBatch {
			return nil, shared.BadRequest(fmt.Sprintf("batch 应在 0–%d 之间, 收到 %d", voiceHomeMaxBatch, *p.Batch))
		}
		lr.Batch = int32(*p.Batch)
	}
	r, err := h.lib.GetVoiceHome(ctx, client.NewMediaRequest(ctx, lr))
	if err != nil {
		return nil, err
	}
	m := r.Msg

	cards, err := h.voiceCards(ctx, voiceHomeMediaIDs(m))
	if err != nil {
		return nil, err
	}
	names, err := h.tagNamesByIDs(ctx, voiceHomeTagIDs(m))
	if err != nil {
		return nil, err
	}
	out, err := voiceHomeOf(p.VoiceType, m, cards, names)
	if err != nil {
		return nil, err
	}
	return api.GetVoiceHome200JSONResponse(out), nil
}

// voiceHomeMediaIDs 要拼卡片的全部各集 (今天的一批、接着听、栏目里的各集与系列的各集)。
func voiceHomeMediaIDs(m *libraryv1.GetVoiceHomeResponse) []int64 {
	var ids []int64
	for _, it := range m.GetToday().GetItems() {
		ids = append(ids, it.GetItem().GetMediaId())
	}
	for _, it := range m.GetContinueListening().GetItems() {
		ids = append(ids, it.GetMediaId())
	}
	for _, sh := range m.GetShelves() {
		for _, it := range sh.GetItems() {
			ids = append(ids, it.GetMediaId())
		}
		for _, s := range sh.GetSeries() {
			for _, it := range s.GetEpisodes() {
				ids = append(ids, it.GetMediaId())
			}
		}
	}
	return ids
}

// voiceHomeTagIDs 要查名字的标签 (今天的一批各集的标签、标签栏目的标签)。
func voiceHomeTagIDs(m *libraryv1.GetVoiceHomeResponse) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	add := func(id int64) {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, it := range m.GetToday().GetItems() {
		for _, t := range it.GetTagIds() {
			add(t)
		}
	}
	for _, sh := range m.GetShelves() {
		add(sh.GetTagId())
	}
	return ids
}

// voiceHomeOf library 的音声页 → 契约, 挂上叫法 (纯函数)。
// 卡片取不到的那集 (两次读之间被删) 跳过; 名字取不到的标签不出, 标签栏目整条不出。
func voiceHomeOf(vt api.VoiceType, m *libraryv1.GetVoiceHomeResponse, cards map[int64]api.MediaCard, tagNames map[int64]string) (api.VoiceHome, error) {
	out := api.VoiceHome{VoiceType: vt, Date: m.GetDate(), TimeZone: m.GetTimeZone(), Seed: m.GetSeed(),
		Entries: []api.VoiceHomeEntry{}, Shelves: []api.VoiceHomeShelf{}}

	today, err := voiceTodayOf(vt, m.GetToday(), cards, tagNames)
	if err != nil {
		return api.VoiceHome{}, err
	}
	out.Today = today

	cont := m.GetContinueListening()
	all, err := voiceQueryInputOf(vt, cont.GetAll())
	if err != nil {
		return api.VoiceHome{}, err
	}
	out.ContinueListening = api.VoiceContinueListening{Title: voiceContinueTitle, Items: voiceQueryItemsOf(cont.GetItems(), cards),
		Total: int(cont.GetTotal()), All: all}

	for _, e := range m.GetEntries() {
		k, err := enumFromProto("entry key", e.GetKey(), voiceHomeEntryKeyFromProto)
		if err != nil {
			return api.VoiceHome{}, err
		}
		tg, err := voiceHomeTargetOf(vt, e.GetTarget())
		if err != nil {
			return api.VoiceHome{}, err
		}
		label, measure := voiceEntryNaming(vt, k)
		out.Entries = append(out.Entries, api.VoiceHomeEntry{Key: k, Label: label, Count: int(e.GetCount()), MeasureWord: measure, Target: tg})
	}

	for _, sh := range m.GetShelves() {
		s, ok, err := voiceShelfOf(vt, sh, cards, tagNames)
		if err != nil {
			return api.VoiceHome{}, err
		}
		if ok {
			out.Shelves = append(out.Shelves, s)
		}
	}
	return out, nil
}

func voiceTodayOf(vt api.VoiceType, b *libraryv1.VoiceTodayBatch, cards map[int64]api.MediaCard, tagNames map[int64]string) (api.VoiceTodayBatch, error) {
	// 总时长取 library 算好的 (这一批各集时长之和), ⛔ 这里不再按卡片加一遍。
	out := api.VoiceTodayBatch{Title: voiceTodayTitle, Batch: int(b.GetBatch()), Items: []api.VoiceTodayItem{}, MeasureWord: shared.VoiceMeasureWord(vt)}
	if b.GetHasNext() {
		next := int(b.GetBatch()) + 1
		out.NextBatch = &next
	}
	for _, it := range b.GetItems() {
		row, ok := voiceQueryItemOf(it.GetItem(), cards)
		if !ok {
			continue
		}
		reason, err := enumFromProto("today reason", it.GetReason(), voiceTodayReasonFromProto)
		if err != nil {
			return api.VoiceTodayBatch{}, err
		}
		tags := []api.TagRef{}
		for _, t := range it.GetTagIds() {
			if name := tagNames[t]; name != "" {
				tags = append(tags, api.TagRef{Id: t, Name: name})
			}
		}
		out.Items = append(out.Items, api.VoiceTodayItem{Card: row.Card, MyProgress: row.MyProgress, MyRating: row.MyRating,
			IsFavorited: row.IsFavorited, Tags: tags, Reason: reason, ReasonLabel: voiceReasonLabel(reason, it.GetItem().GetMyRating())})
	}
	out.TotalDurationSeconds = int(b.GetTotalDurationSec())
	return out, nil
}

func voiceShelfOf(vt api.VoiceType, sh *libraryv1.VoiceHomeShelf, cards map[int64]api.MediaCard, tagNames map[int64]string) (api.VoiceHomeShelf, bool, error) {
	k, err := enumFromProto("shelf kind", sh.GetKind(), voiceHomeShelfKindFromProto)
	if err != nil {
		return api.VoiceHomeShelf{}, false, err
	}
	out := api.VoiceHomeShelf{Kind: k, Items: voiceQueryItemsOf(sh.GetItems(), cards), Series: []api.VoiceSeriesProgress{}, Total: int(sh.GetTotal())}
	switch k {
	case api.VoiceHomeShelfKindUnplayedShort:
		out.Title = voiceListenStatusLabels[api.VoiceListenStatusUnplayed] + voiceShelfTitleJoiner + voiceDurationLabel(0, sh.GetMaxDurationSec())
	case api.VoiceHomeShelfKindHighlyRated:
		out.Title = voiceShelfRatedTitle
	case api.VoiceHomeShelfKindUnfinishedSeries:
		out.Title = voiceShelfSeriesTitle
	case api.VoiceHomeShelfKindTag:
		name := tagNames[sh.GetTagId()]
		if name == "" {
			return api.VoiceHomeShelf{}, false, nil
		}
		out.Title = shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldTag) + voiceShelfTitleJoiner + name
	case api.VoiceHomeShelfKindAuthor:
		out.Title = shared.FacetLabel(api.MediaTypeVoice, api.FacetFieldAuthor) + voiceShelfTitleJoiner + sh.GetAuthor()
	}
	for _, s := range sh.GetSeries() {
		sp := api.VoiceSeriesProgress{Name: s.GetName(), Author: shared.OptStr(s.GetAuthor()), Studio: shared.OptStr(s.GetStudio()),
			CompletedCount: int(s.GetCompletedCount()), EpisodeCount: len(s.GetEpisodes()), Episodes: voiceQueryItemsOf(s.GetEpisodes(), cards)}
		if len(sp.Episodes) == 0 {
			continue // 各集的卡片都取不到 (两次读之间被删), 这个系列不出
		}
		if id := s.GetNextMediaId(); id > 0 {
			sp.NextMediaId = &id
		}
		out.Series = append(out.Series, sp)
	}
	if sh.GetAll() != nil {
		tg, err := voiceHomeTargetOf(vt, sh.GetAll())
		if err != nil {
			return api.VoiceHomeShelf{}, false, err
		}
		out.All = &tg
	}
	if len(out.Items) == 0 && len(out.Series) == 0 {
		return api.VoiceHomeShelf{}, false, nil
	}
	return out, true, nil
}

func voiceHomeTargetOf(vt api.VoiceType, t *libraryv1.VoiceHomeTarget) (api.VoiceHomeTarget, error) {
	k, err := enumFromProto("target kind", t.GetKind(), voiceHomeTargetKindFromProto)
	if err != nil {
		return api.VoiceHomeTarget{}, err
	}
	out := api.VoiceHomeTarget{Kind: k, VoiceType: vt}
	switch k {
	case api.VoiceHomeTargetKindQuery:
		q, err := voiceQueryInputOf(vt, t.GetQuery())
		if err != nil {
			return api.VoiceHomeTarget{}, err
		}
		out.Query = &q
	case api.VoiceHomeTargetKindPicker:
		p, err := enumFromProto("picker", t.GetPicker(), voiceHomePickerFromProto)
		if err != nil {
			return api.VoiceHomeTarget{}, err
		}
		out.Picker = &p
	}
	return out, nil
}

// voiceQueryInputOf library 给的条件 → /browse/voice/query 的请求体 (voiceQueryRequestOf 的逆; 纯形状翻译)。
// 零值 = 不加这个条件, 省略; 不认识的枚举 = 两边版本不一致, 当内部错误。
func voiceQueryInputOf(vt api.VoiceType, t *libraryv1.VoiceQueryTarget) (api.VoiceQueryInput, error) {
	f := t.GetFilter()
	in := api.VoiceQueryInput{VoiceType: vt, Seed: t.Seed}
	if ids := f.GetTagIds(); len(ids) > 0 {
		cp := append([]int64(nil), ids...)
		in.TagIds = &cp
	}
	if f.GetNoTags() {
		in.NoTags = boolPtr(true)
	}
	if f.GetFavoritesOnly() {
		in.FavoritesOnly = boolPtr(true)
	}
	in.Author = shared.OptStr(f.GetAuthor())
	var err error
	if in.SeriesKind, err = optEnumFromProto("series_kind", f.GetSeriesKind(), voiceSeriesKindFromProto); err != nil {
		return api.VoiceQueryInput{}, err
	}
	if in.ListenStatus, err = optEnumFromProto("listen_status", f.GetListenStatus(), voiceListenStatusFromProto); err != nil {
		return api.VoiceQueryInput{}, err
	}
	if in.Rating, err = optEnumFromProto("rating", f.GetRating(), voiceRatingRangeFromProto); err != nil {
		return api.VoiceQueryInput{}, err
	}
	if in.Duration, err = optEnumFromProto("duration", f.GetDuration(), voiceDurationRangeFromProto); err != nil {
		return api.VoiceQueryInput{}, err
	}
	if ds := f.GetDurations(); len(ds) > 0 {
		list := make([]api.VoiceDurationRange, 0, len(ds))
		for _, d := range ds {
			v, err := enumFromProto("durations", d, voiceDurationRangeFromProto)
			if err != nil {
				return api.VoiceQueryInput{}, err
			}
			list = append(list, v)
		}
		in.Durations = &list
	}
	if in.Order, err = optEnumFromProto("order", t.GetOrder(), voiceOrderFromProto); err != nil {
		return api.VoiceQueryInput{}, err
	}
	return in, nil
}

// optEnumFromProto 零值 (UNSPECIFIED) → nil (省略); 其余同 enumFromProto。
func optEnumFromProto[K comparable, V any](field string, k K, m map[K]V) (*V, error) {
	var zero K
	if k == zero {
		return nil, nil
	}
	v, err := enumFromProto(field, k, m)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func boolPtr(b bool) *bool { return &b }
