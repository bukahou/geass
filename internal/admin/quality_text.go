package admin

import (
	"fmt"
	"strconv"
	"strings"
)

// 画质里直接给人看的几句话。

// shortTextEpisodes 「哪几集短了」最多列几集, 其余只说还有几集。
const shortTextEpisodes = 6

// audioClarityName 音频没有清晰度, 那一格写这个。
const audioClarityName = "音频"

func (w workQuality) clarityName() string {
	switch {
	case !w.Measured:
		return ""
	case w.Audio:
		return audioClarityName
	}
	return clarityNames[clarityOf(w.Width, w.Height)]
}

// normalSeconds 本来应该多长: 与登记的片长比出来的给登记的片长, 其余是各集的中位数。
func (w workQuality) normalSeconds() int32 {
	if w.ShortOfRuntime {
		return w.RegisteredSeconds
	}
	return w.Seconds
}

// paddedSource 片源的码率, 只在明显低于播放文件时给; 0 = 没有垫高, 或不知道片源多少。
func (w workQuality) paddedSource() int32 {
	if w.SourceBitrateK > 0 && float64(w.SourceBitrateK) < float64(w.BitrateK)*paddedSourceRatio {
		return w.SourceBitrateK
	}
	return 0
}

// shortText 「第 3 集少 1.7 分钟，第 4 集少 51 秒」; 没有少一截是空串。
func (w workQuality) shortText() string {
	if len(w.Short) == 0 {
		return ""
	}
	if w.ShortOfRuntime {
		return "比登记的片长" + lessText(w.Short[0].Less)
	}
	var parts []string
	for _, e := range w.Short[:min(len(w.Short), shortTextEpisodes)] {
		parts = append(parts, fmt.Sprintf("第 %d 集%s", e.Episode, lessText(e.Less)))
	}
	if more := len(w.Short) - shortTextEpisodes; more > 0 {
		parts = append(parts, fmt.Sprintf("还有 %d 集", more))
	}
	return strings.Join(parts, "，")
}

// lessText 「少 51 秒」「少 1.7 分钟」「少 20 分钟」: 十分钟以上不带小数。
func lessText(seconds int32) string {
	if seconds < 60 {
		return fmt.Sprintf("少 %d 秒", seconds)
	}
	digits := 1
	if seconds >= 600 {
		digits = 0
	}
	return "少 " + strings.TrimSuffix(strconv.FormatFloat(float64(seconds)/60, 'f', digits, 64), ".0") + " 分钟"
}

// notes 侧板里要留意的几句; 没有是空的。
func (w workQuality) notes() []string {
	if !w.Measured {
		return nil
	}
	var out []string
	if k := w.paddedSource(); k > 0 {
		out = append(out, fmt.Sprintf("片源只有 %s k，转码时垫高了。", thousands(k)))
	}
	if registered, ok := registeredClarity[w.RegisteredResolution]; ok && registered != clarityOf(w.Width, w.Height) {
		out = append(out, fmt.Sprintf("资料里写的是 %s，实际播放的是 %s。", w.RegisteredResolution, w.clarityName()))
	}
	if text := w.shortText(); text != "" {
		out = append(out, text+"，可能缺了结尾。")
	}
	if total := int(w.RegisteredEpisodes); !w.Audio && total > len(w.Episodes) && total > 1 {
		out = append(out, fmt.Sprintf("一共 %d 集，量过 %d 集。", total, len(w.Episodes)))
	}
	return out
}

// thousands 1655 → 「1,655」。
func thousands(n int32) string {
	s := strconv.Itoa(int(n))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
