package library

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"time"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// ===== 音声页 (GetVoiceHome) 的规则: 今天的一批、接着听、入口条、随机栏目 =====
//
// ⭐ 数量、频率、栏目定义只在本文件。筛选、排序与计数一律经 VoiceCriteria.admits / admittedSorted /
// countByDefaultOrder —— 与 QueryVoices 同一个判定, ⛔ 不另写第二套: 入口条与栏目给出的条件拿去调 QueryVoices,
// total 与这里的数字相同, 栏目里的各集就是那一页的开头。

// ---- 今天的一批 ----

// todayBatchSizes 每批几集 (按库); 不在表里的库用 todayBatchSizeDefault。
var todayBatchSizes = map[string]int{"audio_drama": 5, "hanmai": 8}

const (
	todayBatchSizeDefault = 5
	// todayRatedEvery 每一批以 1/todayRatedEvery 的概率混进一集「以前听过、我打了高分」的 (按用户、日期、库、批次定)。
	todayRatedEvery = 3
	// todayRatedMinStars 混进来的高分至少几星。
	todayRatedMinStars = 4
	// todayMaxBatch 「换一批」最多换到第几批 (批次越大, 算一批要从第 0 批数过来的次数越多)。
	todayMaxBatch = 999
)

func todayBatchSize(voiceType string) int {
	if n, ok := todayBatchSizes[voiceType]; ok {
		return n
	}
	return todayBatchSizeDefault
}

// todayPool 一集今天落在哪一池。
type todayPool int

const (
	// poolFresh 今天开始时没听过的: 没有播放记录, 或记录是今天才有的 (history 只留最近一次播放时刻,
	// 今天听过的分不出以前听没听过, 一律按没听过 —— 这样听了这一批里的一集, 这一批不会因此换掉)。
	poolFresh todayPool = iota
	// poolRated 今天以前听过、我打了 todayRatedMinStars 星以上的: 偶尔混进一集。
	poolRated
	// poolRest 今天以前听过的其余各集: 没听过的用完了才轮到。
	poolRest
)

// todayPoolOf ok=false = 今天不出 (「不再推荐」的 1–2 星, 与随机顺序同一个判定 voiceRow.notRecommended)。
func todayPoolOf(r voiceRow, dayStart time.Time) (todayPool, bool) {
	switch {
	case r.notRecommended:
		return 0, false
	case r.progress == nil || !r.progress.PlayedAt.Before(dayStart):
		return poolFresh, true
	case r.stars >= todayRatedMinStars:
		return poolRated, true
	}
	return poolRest, true
}

func todayReasonOf(r voiceRow, pool todayPool) libraryv1.VoiceTodayReason {
	switch {
	case pool == poolFresh && r.progress == nil:
		return libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNPLAYED
	case pool == poolFresh:
		return libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_PLAYED_TODAY
	case pool == poolRated:
		return libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_RATED
	case r.progress.Progress.GetIsCompleted():
		return libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_HEARD_BEFORE
	}
	return libraryv1.VoiceTodayReason_VOICE_TODAY_REASON_UNFINISHED
}

// todaySeed 今天的一批的种子: 同一用户、同一当地日期、同一库 ⇒ 同一个; 批次在挑选时另算。
func todaySeed(userID, date, voiceType string) string {
	return "voice-today|v1|" + userID + "|" + date + "|" + voiceType
}

type todayPick struct {
	row    voiceRow
	reason libraryv1.VoiceTodayReason
}

// pickTodayBatch 第 batch 批 (纯函数)。
//
// 做法: 三池各按 (种子, id) 打乱; 主序列 = 没听过的 ++ 以前听过的其余; 第 k 批从主序列接着上一批取,
// 以 1/todayRatedEvery 的概率把其中一格换成高分池的下一集 (位置也由种子定)。主序列取到头就从头再来 (循环)。
// ⇒ 同一天里各批先把没听过的轮一遍才重复; 某一集进出某一池, 只挪动它后面的那些。
// 只有高分池时 (主序列为空) 整批都从高分池取。
func pickTodayBatch(rows []voiceRow, dayStart time.Time, seed string, batch, size int) []todayPick {
	var fresh, rated, rest []keyedRow
	for _, r := range rows {
		pool, ok := todayPoolOf(r, dayStart)
		if !ok {
			continue
		}
		k := keyedRow{r, voiceSortKey{randomKey(seed, r.ID), r.ID}}
		switch pool {
		case poolFresh:
			fresh = append(fresh, k)
		case poolRated:
			rated = append(rated, k)
		default:
			rest = append(rest, k)
		}
	}
	for _, p := range [][]keyedRow{fresh, rated, rest} {
		sort.Slice(p, func(i, j int) bool { return p[i].key.less(p[j].key) })
	}
	main := append(fresh, rest...)
	if len(main) == 0 {
		main, rated = rated, nil
	}
	if len(main) == 0 || size <= 0 {
		return nil
	}

	mainUsed, ratedUsed := 0, 0
	for k := 0; ; k++ {
		withRated := len(rated) > 0 && randomKey(seed+"|rated", int64(k))%todayRatedEvery == 0
		slots := size
		if withRated {
			slots--
		}
		slots = min(slots, len(main))
		if k < batch {
			mainUsed += slots
			if withRated {
				ratedUsed++
			}
			continue
		}
		out := make([]todayPick, 0, slots+1)
		for i := 0; i < slots; i++ {
			r := main[(mainUsed+i)%len(main)].row
			out = append(out, todayPick{r, todayReasonOf(r, mustPool(r, dayStart))})
		}
		if withRated {
			r := rated[ratedUsed%len(rated)].row
			pos := int(randomKey(seed+"|pos", int64(k)) % int64(len(out)+1))
			out = append(out[:pos], append([]todayPick{{r, todayReasonOf(r, mustPool(r, dayStart))}}, out[pos:]...)...)
		}
		return out
	}
}

func mustPool(r voiceRow, dayStart time.Time) todayPool {
	p, _ := todayPoolOf(r, dayStart)
	return p
}

// ---- 接着听 ----

// continueLimit 接着听给几集。
const continueLimit = 5

// continueCriteria 接着听 = 听了一半的, 最近听过在前 (QueryVoices 用这组条件与顺序, 前 continueLimit 集就是这里的)。
func continueCriteria(voiceType string) (VoiceCriteria, libraryv1.VoiceOrder) {
	return VoiceCriteria{VoiceType: voiceType, ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS},
		libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC
}

// ---- 入口条 ----

// homeEntryCriteria 按集数的四格各自的条件 (显示顺序同 homeEntryOrder)。
func homeEntryCriteria(voiceType string) map[libraryv1.VoiceHomeEntryKey]VoiceCriteria {
	return map[libraryv1.VoiceHomeEntryKey]VoiceCriteria{
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_ALL:       {VoiceType: voiceType},
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_UNPLAYED:  {VoiceType: voiceType, ListenStatus: libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED},
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_FAVORITES: {VoiceType: voiceType, FavoritesOnly: true},
		libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_HIGHLY_RATED: {VoiceType: voiceType,
			Rating: libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR},
	}
}

// tagsShownMinPercent 一个库里挂了标签的集至少占百分之几, 才出「标签」(入口条那一格)。
//
// 大部分集都挂了标签时, 按标签找才找得全; 大部分没挂的库 (喊麦几乎全空) 出这一格, 点进去只能找到零星几集,
// 而它占着入口条的位置 —— 所以按数据定, 不按库名写死 (哪个库标全了, 这一格自然出现)。
const tagsShownMinPercent = 50

// libraryShowsTags 这个库要不要出「标签」: rows = 这个库的全部各集, 至少 tagsShownMinPercent% 挂了标签才出; 一集都没有时不出。
// ⭐ 用到「这个库出不出标签」的地方都经这里, ⛔ 不另写比例。
func libraryShowsTags(rows []voiceRow) bool {
	tagged := 0
	for _, r := range rows {
		if len(r.TagIDs) > 0 {
			tagged++
		}
	}
	return len(rows) > 0 && tagged*100 >= len(rows)*tagsShownMinPercent
}

// homeEntryOrder 入口条的显示顺序 (标签那一格只在 libraryShowsTags 时出)。
var homeEntryOrder = []libraryv1.VoiceHomeEntryKey{
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_ALL,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_UNPLAYED,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_FAVORITES,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_HIGHLY_RATED,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_SERIES,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_AUTHORS,
	libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS,
}

// ---- 随机栏目 ----

const (
	// shelfMax 最多几条栏目; 固定的几条不够时用标签 / 作者栏目补到这个数。
	shelfMax = 3
	// shelfItemLimit 按集的栏目抽几集; 补位只挑至少有这么多集的标签 / 作者。
	shelfItemLimit = 6
	// shelfSeriesLimit 系列栏目抽几个系列。
	shelfSeriesLimit = 6
)

// shelfShortDurations 「没听过 · 短的」那一条的时长档 (多选 OR): 最短的两档。叫法按它们合起来的上限格式化。
var shelfShortDurations = []libraryv1.VoiceDurationRange{
	libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT,
	libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM,
}

// shelfShortMaxSec shelfShortDurations 合起来的上限 (秒, 不含); 边界取自 voiceDurationRanges。
func shelfShortMaxSec() int32 {
	var m int32
	for _, k := range shelfShortDurations {
		if d, ok := durationRangeOf(k); ok && d.maxSec > m {
			m = d.maxSec
		}
	}
	return m
}

// shelfSeed 每条栏目自己的随机种子: 由这一次的种子与栏目名定, 32 个十六进制字符 (在 QueryVoices 的种子长度上限内)。
func shelfSeed(seed, name string) string {
	sum := sha256.Sum256([]byte("voice-shelf|v1|" + seed + "|" + name))
	return hex.EncodeToString(sum[:16])
}

func tagShelfName(tagID int64) string { return "tag:" + strconv.FormatInt(tagID, 10) }

func authorShelfName(author string) string { return "author:" + author }

// seriesProgress 一个系列 + 我听到哪 (各集的状态取自我的全部音声记录, 含别的库的集)。
type seriesProgress struct {
	series    VoiceSeries
	items     []*libraryv1.VoiceItem
	completed int
	started   bool
	disliked  bool // 有一集我打的分在「不再推荐」的档位里 (1–2 星)
	next      int64
}

func seriesProgressOf(s VoiceSeries, progress map[int64]*VoiceProgress, marks VoiceMarks) seriesProgress {
	sp := seriesProgress{series: s}
	for _, id := range s.IDs {
		r := voiceRowOf(VoiceEntry{ID: id}, progress[id], marks)
		sp.items = append(sp.items, voiceItemOf(r))
		if r.notRecommended {
			sp.disliked = true
		}
		if r.progress != nil {
			sp.started = true
		}
		if r.listenStatus() == libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_COMPLETED {
			sp.completed++
		} else if sp.next == 0 {
			sp.next = id
		}
	}
	return sp
}

// unfinished 开始听了 (至少一集有记录)、没全听完、没有哪一集被我打了 1–2 星 (随机栏目不出低分)。
func (sp seriesProgress) unfinished() bool {
	return sp.started && sp.completed < len(sp.series.IDs) && !sp.disliked
}
