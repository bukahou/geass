package shared

import (
	"sort"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 作品按什么量词数: 拼「6 部」「8 首 · 52 分钟」「全部 584 集」, 以及 top-facets 默认顺序的叫法「部数最多」。
//
// ⭐ 唯一一份: top-facets 的量词与默认顺序叫法、音声页的今天的一批与入口条 (按集数的格)、
// 音声筛选项的 countMeasureWord、音声系列清单每项的 measureWord、作品页的 volumesMeasureWord、
// 音声卡片的 episodeMeasureWord、跨库计数的各段 (VoiceCountParts) 都从这里取。⛔ 别处不写「部 / 集 / 首」—— 两份必然有一天不一致,
// 同一个库在音声页和筛选条上会用两个量词。
//
// 维度取值的量词 (「位」主演、「个」系列) 不在这里, 在 facetlabel。

// workMeasureWordDefault 一般按「部」数。
const workMeasureWordDefault = "部"

// workMeasureWordsOf 个别类型另有量词: 音声一集一集地数。
//
//mediatype:overrides -- 其余都按「部」数
var workMeasureWordsOf = map[api.MediaType]string{
	api.MediaTypeVoice: "集",
}

// voiceMeasureWordsOf 音声个别库另有量词: 喊麦一首一首地数 (audio_drama 用音声的「集」)。
var voiceMeasureWordsOf = map[api.VoiceType]string{
	api.VoiceTypeHanmai: "首",
}

// WorkMeasureWord 类型 mt 的作品量词; mt 是音声时再按库 vt 取 (vt 为空串 = 不分库, 用音声的「集」)。
func WorkMeasureWord(mt api.MediaType, vt api.VoiceType) string {
	if mt == api.MediaTypeVoice {
		if w, ok := voiceMeasureWordsOf[vt]; ok {
			return w
		}
	}
	if w, ok := workMeasureWordsOf[mt]; ok {
		return w
	}
	return workMeasureWordDefault
}

// VoiceMeasureWord 音声库 vt 的各集按什么量词数 (= WorkMeasureWord(voice, vt)): audio_drama「集」、hanmai「首」。
func VoiceMeasureWord(vt api.VoiceType) string {
	return WorkMeasureWord(api.MediaTypeVoice, vt)
}

// voiceTypeOrder 跨库计数拆开显示时各段的先后: 音声在前, 喊麦在后 (「9 集 · 127 首」)。
var voiceTypeOrder = []api.VoiceType{api.VoiceTypeAudioDrama, api.VoiceTypeHanmai}

// VoiceCountParts 按库拆开的件数 (库 → 件数) → 计数段, 每段带这一库的量词。
//
// 先后按 voiceTypeOrder, 不在其中的库排在后面 (按名字, 量词落到音声的「集」); 件数 <= 0 的库不出段。
// ⛔ 不丢段: 各段之和必须等于输入之和 (契约承诺段之和 = 总数)。没有段时返回空切片 (不是 nil: 必填字段要序列化成 [])。
func VoiceCountParts(counts map[string]int) []api.VoiceCountPart {
	rank := func(vt api.VoiceType) int {
		for i, x := range voiceTypeOrder {
			if x == vt {
				return i
			}
		}
		return len(voiceTypeOrder)
	}
	out := make([]api.VoiceCountPart, 0, len(counts))
	for name, n := range counts {
		if n <= 0 {
			continue
		}
		vt := api.VoiceType(name)
		out = append(out, api.VoiceCountPart{VoiceType: vt, Count: n, MeasureWord: VoiceMeasureWord(vt)})
	}
	sort.Slice(out, func(i, j int) bool {
		if ri, rj := rank(out[i].VoiceType), rank(out[j].VoiceType); ri != rj {
			return ri < rj
		}
		return out[i].VoiceType < out[j].VoiceType
	})
	return out
}
