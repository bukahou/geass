package shared

import (
	"reflect"
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 作品量词: 一般「部」; 音声「集」(不分库也是集), 喊麦「首」。音声各库都要有量词 (加了新库而这里没跟上, 会落到「集」)。
func TestWorkMeasureWord_按类型与库(t *testing.T) {
	for _, c := range []struct {
		mt   api.MediaType
		vt   api.VoiceType
		want string
	}{
		{api.MediaTypeAnime, "", "部"}, {api.MediaTypeAv, "", "部"}, {api.MediaTypeThreed, "", "部"}, {api.MediaTypeClip, "", "部"},
		{api.MediaTypeVoice, "", "集"}, {api.MediaTypeVoice, api.VoiceTypeAudioDrama, "集"}, {api.MediaTypeVoice, api.VoiceTypeHanmai, "首"},
		{api.MediaTypeAnime, api.VoiceTypeHanmai, "部"}, // 库只对音声有意义
	} {
		if got := WorkMeasureWord(c.mt, c.vt); got != c.want {
			t.Errorf("%s/%q: 应 %q, 实际 %q", c.mt, c.vt, c.want, got)
		}
	}
	if VoiceMeasureWord(api.VoiceTypeHanmai) != "首" || VoiceMeasureWord(api.VoiceTypeAudioDrama) != "集" {
		t.Fatal("VoiceMeasureWord 应与 WorkMeasureWord(voice, vt) 相同")
	}
}

// 跨库计数的段: 音声在前喊麦在后 (与输入顺序无关), 0 的库不出段, 不认识的库排最后且不丢 (段之和 = 总数), 没有段时是空切片。
func TestVoiceCountParts_顺序量词与段之和(t *testing.T) {
	got := VoiceCountParts(map[string]int{"hanmai": 127, "audio_drama": 9})
	want := []api.VoiceCountPart{
		{VoiceType: api.VoiceTypeAudioDrama, Count: 9, MeasureWord: "集"},
		{VoiceType: api.VoiceTypeHanmai, Count: 127, MeasureWord: "首"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("跨库应 %+v, 实际 %+v", want, got)
	}
	if got := VoiceCountParts(map[string]int{"hanmai": 2, "audio_drama": 0}); len(got) != 1 || got[0].VoiceType != api.VoiceTypeHanmai || got[0].MeasureWord != "首" {
		t.Fatalf("单库 (另一库 0) 应只有一段喊麦, 实际 %+v", got)
	}
	got = VoiceCountParts(map[string]int{"zz": 1, "hanmai": 1, "asmr": 2, "audio_drama": 3})
	var order []api.VoiceType
	sum := 0
	for _, p := range got {
		order = append(order, p.VoiceType)
		sum += p.Count
	}
	if !reflect.DeepEqual(order, []api.VoiceType{api.VoiceTypeAudioDrama, api.VoiceTypeHanmai, "asmr", "zz"}) || sum != 7 {
		t.Fatalf("不认识的库应排在后面且不丢, 实际 %v (和 %d)", order, sum)
	}
	if got := VoiceCountParts(nil); got == nil || len(got) != 0 {
		t.Fatalf("没有段时应是空切片 (序列化成 []), 实际 %#v", got)
	}
}
