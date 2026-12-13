package detail

import (
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⭐ 说明里的量词随库: 音声「这一集」、喊麦「这一首」; 只改已带说明的档, 不带说明的档仍不带。
func Test评分说明_量词随音声的库(t *testing.T) {
	cases := map[api.VoiceType]string{
		api.VoiceTypeAudioDrama: "以后不再推荐这一集",
		api.VoiceTypeHanmai:     "以后不再推荐这一首",
	}
	for vt, want := range cases {
		levels := ratingLevelsOf(favoriteLevels(), shared.WorkMeasureWord(api.MediaTypeVoice, ""))
		s := &api.MyMediaState{RatingLevels: levels}
		relabelRatingNotes(s, shared.WorkMeasureWord(api.MediaTypeVoice, vt))
		for _, l := range *s.RatingLevels {
			switch {
			case l.Stars <= 2 && (l.Note == nil || *l.Note != want):
				t.Fatalf("%s: %d 星应带「%s」, 实际 %v", vt, l.Stars, want, l.Note)
			case l.Stars > 2 && l.Note != nil:
				t.Fatalf("%s: %d 星不该带说明, 实际 %q", vt, l.Stars, *l.Note)
			}
		}
	}
}

// 没有 myState 或没有星级清单时什么也不做 (作品页取不到个人状态照常打开)。
func Test评分说明_没有清单时不动(t *testing.T) {
	relabelRatingNotes(nil, "首")
	s := &api.MyMediaState{}
	relabelRatingNotes(s, "首")
	if s.RatingLevels != nil {
		t.Fatalf("不该凭空生成星级清单, 实际 %+v", s.RatingLevels)
	}
}
