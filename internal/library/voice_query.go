package library

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"time"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// ===== 音声组合筛选: 素材、条件与规则 =====
//
// ⭐ 素材三路: media 给这一库的全部各集 (作者已拆开、成系列已判好), history 给我的播放记录 (听完已判好),
// favorite 给我的收藏与评分。本文件只做集合比较与排序; ⛔ 不另写作者拆法、成系列门槛或听完阈值。
// ⭐ 本服务自己的规则 (时长档、评分档、随机不出低分、各顺序的并列与空值位置) 只在本文件。

// ErrBadVoiceQuery 组合筛选的参数不合法 (api 层映射成 InvalidArgument)。
var ErrBadVoiceQuery = errors.New("音声筛选参数不合法")

// MediaTypeVoice 音声在 history / favorite 里的类型名。
const MediaTypeVoice = "voice"

// VoiceEntry 一集的目录素材 (media 给的)。
type VoiceEntry struct {
	ID          int64
	DurationSec int32 // 0 = 不知道
	CreatedUnix int64 // 入库时刻 (Unix 秒); 0 = 不知道
	Authors     []string
	TagIDs      []int64
	InSeries    bool
}

// VoiceSeries 这一库的一个系列 (media 给的, 与系列清单同一份: 成系列门槛、类型看第一集、各集顺序都在 media)。
type VoiceSeries struct {
	Name   string
	Studio string
	Author string  // 第一集的作者串
	IDs    []int64 // 各集, 顺序同作品页「同一系列」; 可含别的库的集
}

// VoiceCatalog 这一库的目录素材: 各集 + 系列清单。
type VoiceCatalog struct {
	Entries []VoiceEntry
	Series  []VoiceSeries
}

// VoiceProgress 我对一集的播放记录 (history 给的那一行; 是否听完由 history 判定, 这里原样转交)。
type VoiceProgress struct {
	MediaID  int64
	Progress *historyv1.EpisodeProgress
	PlayedAt time.Time
}

// VoiceMarks 我在音声上的收藏与评分 (favorite 给的)。
type VoiceMarks struct {
	Favorited map[int64]bool
	Stars     map[int64]int32
	// NotRecommendedStars 打了这些星数的不再推荐 (favorite 的评分档位给的, ⛔ 本服务不写这个门槛)。
	NotRecommendedStars map[int32]bool
}

// notRecommended 我给这一集打的分是不是「不再推荐」的那几档 (没打分 = 否)。
// ⭐ 随机顺序、今天的一批、没听完的系列都经这里 (voiceRow.notRecommended), 门槛只有 favorite 一份。
func (m VoiceMarks) notRecommended(id int64) bool {
	s := m.Stars[id]
	return s > 0 && m.NotRecommendedStars[s]
}

// VoiceCatalogSource 这一库的全部各集与系列清单 (media)。
type VoiceCatalogSource interface {
	ListVoiceCatalog(ctx context.Context, voiceType string) (VoiceCatalog, error)
}

// VoiceProgressSource 调用者的全部音声播放记录 (history; 身份经 ctx 透传)。
type VoiceProgressSource interface {
	ListVoiceProgress(ctx context.Context) ([]VoiceProgress, error)
}

// VoiceMarkSource 调用者在音声上的全部收藏与评分 (favorite; 身份经 ctx 透传)。
type VoiceMarkSource interface {
	ListVoiceMarks(ctx context.Context) (VoiceMarks, error)
}

// VoiceSources 组合筛选的三路素材。
type VoiceSources struct {
	Catalog  VoiceCatalogSource
	Progress VoiceProgressSource
	Marks    VoiceMarkSource
}

// ---- 规则 ----

// voiceOrders 可选顺序 (显示顺序); 第一个是默认 (请求不给顺序时用它, 筛选项的部数也按它算)。
var voiceOrders = []libraryv1.VoiceOrder{
	libraryv1.VoiceOrder_VOICE_ORDER_RANDOM,
	libraryv1.VoiceOrder_VOICE_ORDER_ADDED_DESC,
	libraryv1.VoiceOrder_VOICE_ORDER_DURATION_ASC,
	libraryv1.VoiceOrder_VOICE_ORDER_MY_RATING_DESC,
	libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC,
}

// durationRange 一个时长档: [minSec, maxSec), maxSec = 0 表示没有上限。
type durationRange struct {
	key            libraryv1.VoiceDurationRange
	minSec, maxSec int32
}

// voiceDurationRanges 时长档 (短到长) —— 边界只在这里; 筛选项把边界下发, 叫法由网关按边界格式化。
// 下限含、上限不含 (正好 15 分钟算 15–30 那一档); 时长未知 (≤ 0) 的不落任何一档。
var voiceDurationRanges = []durationRange{
	{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_SHORT, 0, 15 * 60},
	{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_MEDIUM, 15 * 60, 30 * 60},
	{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_LONG, 30 * 60, 60 * 60},
	{libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_VERY_LONG, 60 * 60, 0},
}

func (d durationRange) contains(sec int32) bool {
	return sec > 0 && sec >= d.minSec && (d.maxSec == 0 || sec < d.maxSec)
}

func durationRangeOf(key libraryv1.VoiceDurationRange) (durationRange, bool) {
	for _, d := range voiceDurationRanges {
		if d.key == key {
			return d, true
		}
	}
	return durationRange{}, false
}

// voiceRatingRanges 评分档 (显示顺序)。
var voiceRatingRanges = []libraryv1.VoiceRatingRange{
	libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_FIVE,
	libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR,
	libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_THREE,
	libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNRATED,
}

// ratingInRange stars = 0 表示没打分。
func ratingInRange(r libraryv1.VoiceRatingRange, stars int32) bool {
	switch r {
	case libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_FIVE:
		return stars == 5
	case libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_FOUR:
		return stars >= 4
	case libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_AT_LEAST_THREE:
		return stars >= 3
	case libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNRATED:
		return stars == 0
	}
	return false
}

// voiceListenStatuses / voiceSeriesKinds 显示顺序。
var voiceListenStatuses = []libraryv1.VoiceListenStatus{
	libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED,
	libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS,
	libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_COMPLETED,
}

var voiceSeriesKinds = []libraryv1.VoiceSeriesKind{
	libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_IN_SERIES,
	libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_SINGLE,
}

// ---- 一行 = 一集 + 我的状态 ----

type voiceRow struct {
	VoiceEntry
	progress  *VoiceProgress // nil = 没有播放记录
	stars     int32          // 0 = 没打分
	favorited bool
	// notRecommended 我打的分在「不再推荐」的档位里 (VoiceMarks.notRecommended)。
	notRecommended bool
}

// listenStatus 没有记录 = 没听过; 有记录按 history 的判定分听完 / 听了一半 (⛔ 这里不看百分比)。
func (r voiceRow) listenStatus() libraryv1.VoiceListenStatus {
	switch {
	case r.progress == nil:
		return libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNPLAYED
	case r.progress.Progress.GetIsCompleted():
		return libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_COMPLETED
	}
	return libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_IN_PROGRESS
}

// joinVoiceRows 目录 × 播放记录 × 收藏评分 (只留目录里的各集; 别的库的记录不进来)。
func joinVoiceRows(entries []VoiceEntry, progress []VoiceProgress, marks VoiceMarks) []voiceRow {
	byID := progressByID(progress)
	rows := make([]voiceRow, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, voiceRowOf(e, byID[e.ID], marks))
	}
	return rows
}

// voiceRowOf 一集 + 我的播放记录 + 我的标记。
func voiceRowOf(e VoiceEntry, p *VoiceProgress, marks VoiceMarks) voiceRow {
	return voiceRow{VoiceEntry: e, progress: p, stars: marks.Stars[e.ID], favorited: marks.Favorited[e.ID],
		notRecommended: marks.notRecommended(e.ID)}
}

func progressByID(progress []VoiceProgress) map[int64]*VoiceProgress {
	byID := make(map[int64]*VoiceProgress, len(progress))
	for i := range progress {
		byID[progress[i].MediaID] = &progress[i]
	}
	return byID
}

// ---- 条件 ----

// VoiceCriteria 已校验的条件 (全部 AND, 零值 = 不加这个条件)。
type VoiceCriteria struct {
	VoiceType     string
	TagIDs        []int64 // 去重、升序
	NoTags        bool
	Author        string
	SeriesKind    libraryv1.VoiceSeriesKind
	ListenStatus  libraryv1.VoiceListenStatus
	Rating        libraryv1.VoiceRatingRange
	Duration      libraryv1.VoiceDurationRange
	Durations     []libraryv1.VoiceDurationRange // 任一档 (OR); 去重、升序; 与 Duration 不同时给
	FavoritesOnly bool
}

// admits 这一集在 order 顺序下是否出现在列表里 = 符合条件, 且不被这个顺序排除。
// ⭐ 列表、total 与筛选项的部数都走这一个函数 —— 部数「等于只用那一个条件调列表的 total」靠的就是它。
func (c VoiceCriteria) admits(r voiceRow, order libraryv1.VoiceOrder) bool {
	return c.matches(r) && !c.excludedBy(order, r)
}

// excludedBy 随机顺序在没选评分档时不出「不再推荐」的 (1–2 星, 档位由 favorite 给); 别的顺序不排除。
func (c VoiceCriteria) excludedBy(order libraryv1.VoiceOrder, r voiceRow) bool {
	return order == libraryv1.VoiceOrder_VOICE_ORDER_RANDOM &&
		c.Rating == libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNSPECIFIED &&
		r.notRecommended
}

func (c VoiceCriteria) matches(r voiceRow) bool {
	if c.NoTags && len(r.TagIDs) > 0 {
		return false
	}
	for _, t := range c.TagIDs {
		if !containsInt64(r.TagIDs, t) {
			return false
		}
	}
	if c.Author != "" && !containsString(r.Authors, c.Author) {
		return false
	}
	switch c.SeriesKind {
	case libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_IN_SERIES:
		if !r.InSeries {
			return false
		}
	case libraryv1.VoiceSeriesKind_VOICE_SERIES_KIND_SINGLE:
		if r.InSeries {
			return false
		}
	}
	if c.ListenStatus != libraryv1.VoiceListenStatus_VOICE_LISTEN_STATUS_UNSPECIFIED && r.listenStatus() != c.ListenStatus {
		return false
	}
	if c.Rating != libraryv1.VoiceRatingRange_VOICE_RATING_RANGE_UNSPECIFIED && !ratingInRange(c.Rating, r.stars) {
		return false
	}
	if c.Duration != libraryv1.VoiceDurationRange_VOICE_DURATION_RANGE_UNSPECIFIED {
		d, _ := durationRangeOf(c.Duration)
		if !d.contains(r.DurationSec) {
			return false
		}
	}
	if len(c.Durations) > 0 && !inAnyDurationRange(c.Durations, r.DurationSec) {
		return false
	}
	if c.FavoritesOnly && !r.favorited {
		return false
	}
	return true
}

func inAnyDurationRange(keys []libraryv1.VoiceDurationRange, sec int32) bool {
	for _, k := range keys {
		if d, ok := durationRangeOf(k); ok && d.contains(sec) {
			return true
		}
	}
	return false
}

func containsInt64(xs []int64, v int64) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func containsString(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// ---- 顺序 ----

// voiceSortKey 升序比较的四元组; 最后总落到 id, 所以任意两集的键都不相等 (键集翻页因此不重不漏)。
type voiceSortKey [4]int64

func (a voiceSortKey) less(b voiceSortKey) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// sortKeyOf 各顺序的键 (并列与空值位置都写在这里):
//   - 随机: (sha256(种子, id) 的前 63 位, id)
//   - 最近入库: 入库时刻倒序, id 倒序 (不知道入库时刻的排最后)
//   - 时长从短到长: 时长未知的最后; 同样长按最近入库
//   - 我的评分: 没打分的最后; 星数倒序; 同分按最近入库
//   - 最近听过: 没听过的最后; 最近一次播放倒序 (毫秒); 同一时刻按最近入库
func sortKeyOf(order libraryv1.VoiceOrder, seed string, r voiceRow) voiceSortKey {
	added := [2]int64{-r.CreatedUnix, -r.ID}
	switch order {
	case libraryv1.VoiceOrder_VOICE_ORDER_RANDOM:
		return voiceSortKey{randomKey(seed, r.ID), r.ID}
	case libraryv1.VoiceOrder_VOICE_ORDER_DURATION_ASC:
		return voiceSortKey{boolKey(r.DurationSec <= 0), int64(r.DurationSec), added[0], added[1]}
	case libraryv1.VoiceOrder_VOICE_ORDER_MY_RATING_DESC:
		return voiceSortKey{boolKey(r.stars == 0), -int64(r.stars), added[0], added[1]}
	case libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC:
		var played int64
		if r.progress != nil {
			played = r.progress.PlayedAt.UnixMilli()
		}
		return voiceSortKey{boolKey(r.progress == nil), -played, added[0], added[1]}
	}
	return voiceSortKey{added[0], added[1]}
}

func boolKey(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// randomKey sha256(seed, 0, id 的 8 字节大端) 的前 8 字节右移一位 (落在 int64 的非负区间)。
// 每集的位置只取决于种子与它自己: 别的集进出列表不会让它换位置。
func randomKey(seed string, id int64) int64 {
	h := sha256.New()
	h.Write([]byte(seed))
	h.Write([]byte{0})
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(id))
	h.Write(b[:])
	return int64(binary.BigEndian.Uint64(h.Sum(nil)[:8]) >> 1)
}
