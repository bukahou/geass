package shared

import api "github.com/bukahou/geass/gen/openapi/v2"

// 作品按什么量词数: 拼「6 部」「8 首 · 52 分钟」「全部 584 集」, 以及 top-facets 默认顺序的叫法「部数最多」。
//
// ⭐ 唯一一份: top-facets 的量词与默认顺序叫法、音声页的今天的一批与入口条 (按集数的格)、
// 音声筛选项的 countMeasureWord、音声系列清单每项的 measureWord、作品页的 volumesMeasureWord 都从这里取。⛔ 别处不写「部 / 集 / 首」—— 两份必然有一天不一致,
// 同一个库在音声页和筛选条上会用两个量词。
//
// 维度取值的量词 (「位」主演、「个」系列) 不在这里, 在 facetlabel。

// workMeasureWordDefault 一般按「部」数。
const workMeasureWordDefault = "部"

// workMeasureWordsOf 个别类型另有量词: 音声一集一集地数。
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
