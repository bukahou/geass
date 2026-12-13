package shared

import (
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
