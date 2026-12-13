package library

import (
	"context"
	"sort"
	"time"
	// 「今天」按客户端给的 IANA 时区算: 时区库编进二进制, 不依赖运行镜像里有没有 /usr/share/zoneinfo。
	_ "time/tzdata"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// voiceHomeDefaultZone 请求没给时区时用的 (站点时区)。
const voiceHomeDefaultZone = "Asia/Tokyo"

// voiceHomeZoneMax 时区名最长几字节 (IANA 名都远短于它)。
const voiceHomeZoneMax = 64

// localDay 按时区取「今天」: 当地日期 (YYYY-MM-DD) 与当地零点。空串 = 站点时区; 认不出 ⇒ ErrBadVoiceQuery。
// ⛔ 不收 Local: 那是服务进程所在机器的时区, 不是客户端的。
func localDay(zone string, now time.Time) (name, date string, dayStart time.Time, err error) {
	if zone == "" {
		zone = voiceHomeDefaultZone
	}
	if len(zone) > voiceHomeZoneMax || zone == "Local" {
		return "", "", time.Time{}, badVoiceQuery("time_zone 不认识: %q (要 IANA 时区名, 如 Asia/Tokyo)", zone)
	}
	loc, lerr := time.LoadLocation(zone)
	if lerr != nil {
		return "", "", time.Time{}, badVoiceQuery("time_zone 不认识: %q (要 IANA 时区名, 如 Asia/Tokyo)", zone)
	}
	y, m, d := now.In(loc).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, loc)
	return zone, start.Format(time.DateOnly), start, nil
}

// GetVoiceHome 音声页。参数不合法 → ErrBadVoiceQuery; 任一路素材取不到 → 原样返回错误。userID 是今天的一批的种子的一部分。
func (s *VoiceQueryService) GetVoiceHome(ctx context.Context, userID string, req *libraryv1.GetVoiceHomeRequest) (*libraryv1.GetVoiceHomeResponse, error) {
	vt := req.GetVoiceType()
	if vt == "" {
		return nil, badVoiceQuery("voice_type 必填 (audio_drama / hanmai)")
	}
	batch := int(req.GetBatch())
	if batch < 0 || batch > todayMaxBatch {
		return nil, badVoiceQuery("batch 应在 0–%d 之间, 收到 %d", todayMaxBatch, batch)
	}
	if req.Seed != nil && (req.GetSeed() == "" || len(req.GetSeed()) > voiceSeedMax) {
		return nil, badVoiceQuery("seed 长度应为 1–%d 字节", voiceSeedMax)
	}
	zone, date, dayStart, err := localDay(req.GetTimeZone(), s.now())
	if err != nil {
		return nil, err
	}
	seed := req.GetSeed()
	if req.Seed == nil {
		seed = s.newSeed()
	}

	d, err := s.loadData(ctx, vt)
	if err != nil {
		return nil, err
	}
	return &libraryv1.GetVoiceHomeResponse{
		Date: date, TimeZone: zone, Seed: seed,
		Today:             todayBatchOf(d.rows, dayStart, todaySeed(userID, date, vt), batch, todayBatchSize(vt)),
		ContinueListening: continueOf(d.rows, vt),
		Entries:           homeEntriesOf(d, vt),
		Shelves:           homeShelvesOf(d, vt, seed),
	}, nil
}

func todayBatchOf(rows []voiceRow, dayStart time.Time, seed string, batch, size int) *libraryv1.VoiceTodayBatch {
	out := &libraryv1.VoiceTodayBatch{Batch: int32(batch), Items: []*libraryv1.VoiceTodayItem{}, HasNext: batch < todayMaxBatch}
	for _, p := range pickTodayBatch(rows, dayStart, seed, batch, size) {
		out.Items = append(out.Items, &libraryv1.VoiceTodayItem{Item: voiceItemOf(p.row), TagIds: p.row.TagIDs, Reason: p.reason})
		out.TotalDurationSec += int64(max(p.row.DurationSec, 0))
	}
	return out
}

func continueOf(rows []voiceRow, vt string) *libraryv1.VoiceContinue {
	c, order := continueCriteria(vt)
	list := admittedSorted(rows, c, order, "")
	out := &libraryv1.VoiceContinue{Items: []*libraryv1.VoiceItem{}, Total: int64(len(list)), All: queryTarget(c, order, nil)}
	for _, k := range list[:min(continueLimit, len(list))] {
		out.Items = append(out.Items, voiceItemOf(k.row))
	}
	return out
}

func homeEntriesOf(d voiceData, vt string) []*libraryv1.VoiceHomeEntry {
	byCount := homeEntryCriteria(vt)
	tagSet, authorSet := voiceDimensionSets(d.rows)
	showTags := libraryShowsTags(d.rows)
	out := make([]*libraryv1.VoiceHomeEntry, 0, len(homeEntryOrder))
	for _, key := range homeEntryOrder {
		if key == libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS && !showTags {
			continue
		}
		e := &libraryv1.VoiceHomeEntry{Key: key}
		switch key {
		case libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_SERIES:
			e.Count = int64(len(d.series))
			e.Target = &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_SERIES_LIST}
		case libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_AUTHORS:
			e.Count = int64(len(authorSet))
			e.Target = pickerTarget(libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_AUTHOR)
		case libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS:
			e.Count = int64(len(tagSet))
			e.Target = pickerTarget(libraryv1.VoiceHomePicker_VOICE_HOME_PICKER_TAG)
		default:
			c := byCount[key]
			e.Count = int64(countByDefaultOrder(d.rows, c))
			e.Target = &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY,
				Query: queryTarget(c, libraryv1.VoiceOrder_VOICE_ORDER_UNSPECIFIED, nil)}
		}
		out = append(out, e)
	}
	return out
}

func pickerTarget(p libraryv1.VoiceHomePicker) *libraryv1.VoiceHomeTarget {
	return &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_PICKER, Picker: p}
}

// queryTarget 条件 → QueryVoices 原样可用的 filter / order / seed。
func queryTarget(c VoiceCriteria, order libraryv1.VoiceOrder, seed *string) *libraryv1.VoiceQueryTarget {
	return &libraryv1.VoiceQueryTarget{Filter: c.filter(), Order: order, Seed: seed}
}

// filter 已校验的条件 → 请求里的 filter (criteriaOf 的逆)。
func (c VoiceCriteria) filter() *libraryv1.VoiceFilter {
	return &libraryv1.VoiceFilter{
		VoiceType: c.VoiceType, TagIds: append([]int64(nil), c.TagIDs...), NoTags: c.NoTags, Author: c.Author,
		SeriesKind: c.SeriesKind, ListenStatus: c.ListenStatus, Rating: c.Rating, Duration: c.Duration,
		Durations: append([]libraryv1.VoiceDurationRange(nil), c.Durations...), FavoritesOnly: c.FavoritesOnly,
	}
}

// homeShelvesOf 随机栏目: 固定三条 (各自有内容才出现) + 不够 shelfMax 条时用标签补。
// 每条按自己的种子 (shelfSeed) 随机抽; 按集的栏目 = 用 all 的条件与种子调 QueryVoices 的第一页开头。
func homeShelvesOf(d voiceData, vt, seed string) []*libraryv1.VoiceHomeShelf {
	out := []*libraryv1.VoiceHomeShelf{}
	short := VoiceCriteria{VoiceType: vt, ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED,
		Durations: append([]libraryv1.VoiceDurationRange(nil), shelfShortDurations...)}
	if sh := episodeShelf(d.rows, libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNPLAYED_SHORT, short, shelfSeed(seed, "unplayed-short")); sh != nil {
		sh.MaxDurationSec = shelfShortMaxSec()
		out = append(out, sh)
	}
	rated := VoiceCriteria{VoiceType: vt, Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR}
	if sh := episodeShelf(d.rows, libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_HIGHLY_RATED, rated, shelfSeed(seed, "highly-rated")); sh != nil {
		out = append(out, sh)
	}
	if sh := unfinishedSeriesShelf(d, shelfSeed(seed, "unfinished-series")); sh != nil {
		out = append(out, sh)
	}
	if need := shelfMax - len(out); need > 0 {
		out = append(out, fillerShelves(d.rows, vt, shelfSeed(seed, "fillers"), seed, need)...)
	}
	return out
}

// episodeShelf 按集的栏目; 一集都没有时 nil (不出现)。
func episodeShelf(rows []voiceRow, kind libraryv1.VoiceHomeShelfKind, c VoiceCriteria, seed string) *libraryv1.VoiceHomeShelf {
	order := libraryv1.VoiceOrder_VOICE_ORDER_RANDOM
	list := admittedSorted(rows, c, order, seed)
	if len(list) == 0 {
		return nil
	}
	sh := &libraryv1.VoiceHomeShelf{Kind: kind, Items: []*libraryv1.VoiceItem{}, Series: []*libraryv1.VoiceSeriesProgress{},
		Total: int64(len(list)),
		All:   &libraryv1.VoiceHomeTarget{Kind: libraryv1.VoiceHomeTargetKind_VOICE_HOME_TARGET_KIND_QUERY, Query: queryTarget(c, order, &seed)}}
	for _, k := range list[:min(shelfItemLimit, len(list))] {
		sh.Items = append(sh.Items, voiceItemOf(k.row))
	}
	return sh
}

// unfinishedSeriesShelf 没听完的系列 (见 seriesProgress.unfinished), 按种子随机抽 shelfSeriesLimit 个; 没有时 nil。
// 「全部」缺失: QueryVoices 按集筛, 表达不了「按系列」。
func unfinishedSeriesShelf(d voiceData, seed string) *libraryv1.VoiceHomeShelf {
	type keyed struct {
		sp  seriesProgress
		key int64
	}
	var list []keyed
	for _, s := range d.series {
		if len(s.IDs) == 0 {
			continue
		}
		if sp := seriesProgressOf(s, d.progress, d.marks); sp.unfinished() {
			// 一集只属于一个系列, 第一集的 id 就能定这个系列在随机顺序里的位置
			list = append(list, keyed{sp, randomKey(seed, s.IDs[0])})
		}
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].key != list[j].key {
			return list[i].key < list[j].key
		}
		return list[i].sp.series.IDs[0] < list[j].sp.series.IDs[0]
	})
	sh := &libraryv1.VoiceHomeShelf{Kind: libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_UNFINISHED_SERIES,
		Items: []*libraryv1.VoiceItem{}, Series: []*libraryv1.VoiceSeriesProgress{}, Total: int64(len(list))}
	for _, k := range list[:min(shelfSeriesLimit, len(list))] {
		sh.Series = append(sh.Series, &libraryv1.VoiceSeriesProgress{
			Name: k.sp.series.Name, Studio: k.sp.series.Studio, Author: k.sp.series.Author,
			Episodes: k.sp.items, CompletedCount: int32(k.sp.completed), NextMediaId: k.sp.next,
		})
	}
	return sh
}

// fillerShelves 补位栏目: 在默认顺序下至少有 shelfItemLimit 集的标签与作者里 (两种混在一起) 按种子随机挑 need 个。
func fillerShelves(rows []voiceRow, vt, pickSeed, seed string, need int) []*libraryv1.VoiceHomeShelf {
	tagSet, authorSet := voiceDimensionSets(rows)
	type cand struct {
		crit VoiceCriteria
		name string // 栏目名 (定这条栏目自己的种子)
		key  int64
	}
	var cands []cand
	add := func(c VoiceCriteria, name string) {
		if countByDefaultOrder(rows, c) >= shelfItemLimit {
			cands = append(cands, cand{c, name, randomKey(pickSeed+"|"+name, 0)})
		}
	}
	for t := range tagSet {
		add(VoiceCriteria{VoiceType: vt, TagIDs: []int64{t}}, tagShelfName(t))
	}
	for a := range authorSet {
		add(VoiceCriteria{VoiceType: vt, Author: a}, authorShelfName(a))
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].key != cands[j].key {
			return cands[i].key < cands[j].key
		}
		return cands[i].name < cands[j].name
	})
	var out []*libraryv1.VoiceHomeShelf
	for _, c := range cands[:min(need, len(cands))] {
		kind := libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_TAG
		if c.crit.Author != "" {
			kind = libraryv1.VoiceHomeShelfKind_VOICE_HOME_SHELF_KIND_AUTHOR
		}
		if sh := episodeShelf(rows, kind, c.crit, shelfSeed(seed, c.name)); sh != nil {
			if len(c.crit.TagIDs) == 1 {
				sh.TagId = c.crit.TagIDs[0]
			}
			sh.Author = c.crit.Author
			out = append(out, sh)
		}
	}
	return out
}
