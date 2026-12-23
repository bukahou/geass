package admin

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// 画质的全部规则: 清晰度怎么分、什么算偏低、什么算少了一截、标记什么时候失效。别处只用这里的结论。

const (
	// 1080p 的播放文件低于这条线算偏低 (kbps)。请求可以在范围内另给一条, 随响应下发, 前端不另写。
	defaultBitrateLineK = 2000
	minBitrateLineK     = 500
	maxBitrateLineK     = 8000
	bitrateLineStepK    = 100

	audioBitrateLineK = 128 // 音频低于这么多算偏低 (kbps)

	// 片源码率低于播放文件的这个比例时, 说明转码把它垫高了, 要一起列出来
	paddedSourceRatio = 0.9
)

// 少了一截的判定。
const (
	shortMinEpisodes   = 4   // 至少几集才能看出「正常一集多长」
	shortNoticeSeconds = 20  // 比中位数短这么多秒才算短; 各集长短本来就参差的作品放宽到 shortSpreadFactor 倍离散程度
	shortSpreadFactor  = 8   // 离散程度 = 各集与中位数之差的中位数 (MAD)
	shortAlarmSeconds  = 45  // 至少有一集短得超过这么多秒才报, 否则多半只是片头片尾不同
	shortRuntimeRatio  = 0.9 // 单集的作品: 短于登记片长的这个比例才算
)

// clarity 清晰度的档位, 从好到差。
type clarity uint8

const (
	clarity4K clarity = iota
	clarity1080p
	clarity720p
	clarity480p
)

var clarityNames = [...]string{clarity4K: "4K", clarity1080p: "1080p", clarity720p: "720p", clarity480p: "480p"}

// registeredClarity 资料里登记的写法 → 档位。
var registeredClarity = map[string]clarity{"2160p": clarity4K, "1080p": clarity1080p, "720p": clarity720p, "480p": clarity480p}

// clarityOf 按画面大小分档。只看高会把宽银幕的片子 (1920×816) 分低, 只看宽会把 4:3 的 (1440×1080) 分低:
// 把高折成 16:9 的宽, 与实际的宽取大的那个。
func clarityOf(width, height int32) clarity {
	const full4K, full1080p, full720p = 3000 * 9, 1800 * 9, 1200 * 9 // 宽 × 9, 免得除出小数
	switch wide := max(width*9, height*16); {
	case wide >= full4K:
		return clarity4K
	case wide >= full1080p:
		return clarity1080p
	case wide >= full720p:
		return clarity720p
	default:
		return clarity480p
	}
}

// lowReason 为什么算偏低; 空 = 不偏低。
type lowReason string

const (
	lowNone    lowReason = ""
	lowSD      lowReason = "sd"
	lowHD      lowReason = "hd"
	lowBitrate lowReason = "bitrate"
	lowAudio   lowReason = "audio"
)

// episodeMeasure 一集量到的数 (media_quality 的一行)。
type episodeMeasure struct {
	Episode        int32
	Width          int32 // 0 = 这一集只量了时长
	Height         int32
	BitrateK       int32
	SourceBitrateK int32
	Seconds        int32
	MeasuredAt     time.Time
}

// shortEpisode 短了一截的一集。
type shortEpisode struct {
	Episode int32
	Less    int32 // 少了多少秒
}

// workRef 一部作品。各媒体表的编号会撞, 必须与类型联用。
type workRef struct {
	MediaType string
	ID        int64
}

func (r workRef) String() string { return fmt.Sprintf("%s:%d", r.MediaType, r.ID) }

// workQuality 一部作品的画质。偏不偏低要看码率线, 不存在这里 (见 low)。
type workQuality struct {
	workRef
	AddedAt time.Time
	Audio   bool
	// Measured = false: 还没量, 下面从 Width 到 Seconds 都是零值
	Measured       bool
	Width          int32
	Height         int32
	BitrateK       int32
	SourceBitrateK int32 // 0 = 不知道
	Seconds        int32 // 一集多长 (多集取中位数)
	// PictureEpisode: 宽高与码率取自第几集
	PictureEpisode int32
	Episodes       []episodeMeasure

	RegisteredEpisodes   int32
	RegisteredSeconds    int32  // 登记的片长, 0 = 没有可比的
	RegisteredResolution string // 登记的清晰度, 空 = 没有可比的

	Short          []shortEpisode
	ShortOfRuntime bool // Short 是和登记的片长比出来的

	Marked *qualityMarkRow // 库里的标记, 是否还有效见 mark
}

// low 按这条码率线算不算偏低。4K 不看码率。
func (w workQuality) low(bitrateLineK int32) lowReason {
	switch {
	case !w.Measured:
		return lowNone
	case w.Audio:
		if w.BitrateK < audioBitrateLineK {
			return lowAudio
		}
		return lowNone
	}
	switch c := clarityOf(w.Width, w.Height); {
	case c == clarity480p:
		return lowSD
	case c == clarity720p:
		return lowHD
	case c == clarity1080p && w.BitrateK < bitrateLineK:
		return lowBitrate
	}
	return lowNone
}

// measure 用各集 (按集号排好) 量到的数填好其余字段。画面取最前面量过画面的那一集; 一集都没有 = 还没量。
func (w *workQuality) measure(episodes []episodeMeasure) {
	i := slices.IndexFunc(episodes, func(e episodeMeasure) bool { return e.Width > 0 && e.Height > 0 && e.BitrateK > 0 })
	if i < 0 {
		return
	}
	picture := episodes[i]
	w.Measured, w.Episodes, w.PictureEpisode = true, episodes, picture.Episode
	w.Width, w.Height, w.BitrateK = picture.Width, picture.Height, picture.BitrateK
	if picture.SourceBitrateK > 0 {
		w.SourceBitrateK = picture.SourceBitrateK
	}
	w.Seconds = int32(math.Round(medianSeconds(episodes)))
	if len(episodes) >= shortMinEpisodes {
		w.Short = findShortEpisodes(episodes)
	} else if registered := float64(w.RegisteredSeconds); registered > 0 && medianSeconds(episodes) < registered*shortRuntimeRatio {
		w.ShortOfRuntime = true
		w.Short = []shortEpisode{{Episode: picture.Episode, Less: w.RegisteredSeconds - w.Seconds}}
	}
}

func median(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func medianSeconds(episodes []episodeMeasure) float64 {
	seconds := make([]float64, len(episodes))
	for i, e := range episodes {
		seconds[i] = float64(e.Seconds)
	}
	return median(seconds)
}

// findShortEpisodes 哪几集比正常的短一截。
func findShortEpisodes(episodes []episodeMeasure) []shortEpisode {
	if len(episodes) < shortMinEpisodes {
		return nil
	}
	usual := medianSeconds(episodes)
	spread := make([]float64, len(episodes))
	for i, e := range episodes {
		spread[i] = math.Abs(float64(e.Seconds) - usual)
	}
	threshold := max(shortNoticeSeconds, median(spread)*shortSpreadFactor)
	var (
		out   []shortEpisode
		alarm bool
	)
	for _, e := range episodes {
		less := usual - float64(e.Seconds)
		if less <= threshold {
			continue
		}
		episode := shortEpisode{Episode: e.Episode, Less: int32(math.Round(less))}
		alarm = alarm || episode.Less > shortAlarmSeconds
		out = append(out, episode)
	}
	if !alarm {
		return nil
	}
	return out
}

// qualityMark 对画质的处理; 值就是写进操作记录的文字。
type qualityMark string

const (
	markNone     qualityMark = "none"
	markReplace  qualityMark = "replace"  // 要换源
	markAccepted qualityMark = "accepted" // 就这样
)

// qualityMarkRow 库里的一个标记。
type qualityMarkRow struct {
	Mark     qualityMark
	At       time.Time
	Snapshot *qualitySnapshot // 标的时候量到的数; nil = 没有记 (不是后台写的)
}

// qualitySnapshot 标的时候量到的数。
type qualitySnapshot struct {
	Width          int32   `json:"width,omitempty"`
	Height         int32   `json:"height,omitempty"`
	BitrateK       int32   `json:"bitrate_k"`
	SourceBitrateK int32   `json:"source_bitrate_k,omitempty"`
	Seconds        int32   `json:"seconds"`
	ShortEpisodes  []int32 `json:"short_episodes,omitempty"`
}

// snapshot 记下现在量到的数。集数再多也只记前几十集: 明细列只有 500 字。
func (w workQuality) snapshot() qualitySnapshot {
	const maxShortEpisodes = 60
	out := qualitySnapshot{Width: w.Width, Height: w.Height, BitrateK: w.BitrateK, SourceBitrateK: w.SourceBitrateK, Seconds: w.Seconds}
	for _, e := range w.Short[:min(len(w.Short), maxShortEpisodes)] {
		out.ShortEpisodes = append(out.ShortEpisodes, e.Episode)
	}
	return out
}

// mark 现在还有效的标记。标记跟着当时那个文件走:
//   - 就这样: 文件换过就失效, 由人再看一次
//   - 要换源: 文件换过、并且不再偏低也不再少一截, 就算换好了; 换了还是低的留着
//
// 这里的偏低用默认的码率线: 标记的状态不能随页面上调的线变。
func (w workQuality) mark() qualityMark {
	if w.Marked == nil {
		return markNone
	}
	if w.fileChangedSince(*w.Marked) {
		fixed := w.low(defaultBitrateLineK) == lowNone && len(w.Short) == 0
		if w.Marked.Mark == markAccepted || fixed {
			return markNone
		}
	}
	return w.Marked.Mark
}

// fileChangedSince 标过之后, 当时看的那几个文件有没有换过: 量画面的那一集, 以及那时和现在短了的集。
// 不看其他集 —— 追更的作品每周都会多一集, 那不是换源。
// 音频的表里没有量的时间, 改看码率与时长变没变。
func (w workQuality) fileChangedSince(m qualityMarkRow) bool {
	if w.Audio {
		return m.Snapshot != nil && (m.Snapshot.BitrateK != w.BitrateK || m.Snapshot.Seconds != w.Seconds)
	}
	judged := map[int32]bool{w.PictureEpisode: true}
	for _, e := range w.Short {
		judged[e.Episode] = true
	}
	if m.Snapshot != nil {
		for _, episode := range m.Snapshot.ShortEpisodes {
			judged[episode] = true
		}
	}
	return slices.ContainsFunc(w.Episodes, func(e episodeMeasure) bool { return judged[e.Episode] && e.MeasuredAt.After(m.At) })
}
