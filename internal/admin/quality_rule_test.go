package admin

import (
	"reflect"
	"testing"
	"time"
)

func Test清晰度_宽银幕与4比3不分低(t *testing.T) {
	for _, tc := range []struct {
		width, height int32
		want          clarity
	}{
		{3840, 2160, clarity4K}, {3840, 1600, clarity4K}, {3000, 1200, clarity4K}, {2999, 1200, clarity1080p},
		{1920, 1080, clarity1080p}, {1920, 816, clarity1080p}, {1440, 1080, clarity1080p}, {1800, 750, clarity1080p}, {1799, 750, clarity720p},
		{1280, 720, clarity720p}, {1280, 536, clarity720p}, {960, 720, clarity720p}, {1200, 500, clarity720p}, {1199, 500, clarity480p},
		{854, 480, clarity480p}, {960, 540, clarity480p}, {640, 480, clarity480p},
	} {
		if got := clarityOf(tc.width, tc.height); got != tc.want {
			t.Errorf("%d×%d 应是 %s, 实际 %s", tc.width, tc.height, clarityNames[tc.want], clarityNames[got])
		}
	}
}

func Test偏低_各档与码率线(t *testing.T) {
	video := func(width, height, k int32) workQuality {
		return workQuality{Measured: true, Width: width, Height: height, BitrateK: k}
	}
	for name, tc := range map[string]struct {
		w    workQuality
		line int32
		want lowReason
	}{
		"4K 不看码率":     {video(3840, 2160, 300), 2000, lowNone},
		"1080p 差一点":   {video(1920, 1080, 1999), 2000, lowBitrate},
		"1080p 正好在线上": {video(1920, 1080, 2000), 2000, lowNone},
		"线调高就算偏低":     {video(1920, 1080, 2000), 3000, lowBitrate},
		"线调低就不算":      {video(1920, 1080, 1999), 1000, lowNone},
		"720p 码率再高也算": {video(1280, 720, 9000), 2000, lowHD},
		"480p":        {video(854, 480, 9000), 2000, lowSD},
		"音频低":         {workQuality{Audio: true, Measured: true, BitrateK: 127}, 2000, lowAudio},
		"音频正好在线上":     {workQuality{Audio: true, Measured: true, BitrateK: 128}, 8000, lowNone},
		"没量过不算偏低":     {workQuality{}, 2000, lowNone},
	} {
		if got := tc.w.low(tc.line); got != tc.want {
			t.Errorf("%s: 应为 %q, 实际 %q", name, tc.want, got)
		}
	}
}

func episodesOf(seconds ...int32) []episodeMeasure {
	var out []episodeMeasure
	for i, s := range seconds {
		out = append(out, episodeMeasure{Episode: int32(i + 1), Seconds: s})
	}
	return out
}

func Test少一截_多集(t *testing.T) {
	for name, tc := range map[string]struct {
		episodes []episodeMeasure
		want     []shortEpisode
	}{
		"都一样长":     {episodesOf(1400, 1400, 1401, 1399, 1400), nil},
		"有一集短很多":   {episodesOf(1400, 1400, 900, 1400, 1400), []shortEpisode{{3, 500}}},
		"短 45 秒不报": {episodesOf(1400, 1400, 1355, 1400, 1400), nil},
		"短 46 秒才报": {episodesOf(1400, 1400, 1354, 1400, 1400), []shortEpisode{{3, 46}}},
		"有一集够报, 只短 21 秒的也一起列": {episodesOf(1400, 1379, 1300, 1400, 1400), []shortEpisode{{2, 21}, {3, 100}}},
		"只短 20 秒的不列":          {episodesOf(1400, 1380, 1300, 1400, 1400), []shortEpisode{{3, 100}}},
		"长的不算":                {episodesOf(1400, 1400, 1400, 1400, 2800), nil},
		"三集看不出来":              {episodesOf(1400, 1400, 100), nil},
		// 离散程度 30 秒 ⇒ 短过 240 秒才算
		"本来就参差的放宽":  {episodesOf(1400, 1430, 1370, 1430, 1370, 1200), nil},
		"参差里特别短的仍报": {episodesOf(1400, 1430, 1370, 1430, 1370, 1100), []shortEpisode{{6, 285}}},
	} {
		if got := findShortEpisodes(tc.episodes); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: 应为 %v, 实际 %v", name, tc.want, got)
		}
	}
}

func Test少一截_单集与登记的片长比(t *testing.T) {
	film := func(registered, seconds int32) workQuality {
		w := workQuality{RegisteredSeconds: registered}
		w.measure([]episodeMeasure{{Episode: 1, Width: 1920, Height: 1080, BitrateK: 5000, Seconds: seconds}})
		return w
	}
	if w := film(6000, 5400); w.Short != nil {
		t.Errorf("正好九成不算短, 实际 %v", w.Short)
	}
	w := film(6000, 5399)
	if !reflect.DeepEqual(w.Short, []shortEpisode{{1, 601}}) || !w.ShortOfRuntime || w.shortText() != "比登记的片长少 10 分钟" || w.normalSeconds() != 6000 {
		t.Errorf("不到九成要报, 实际 %v / %v / %q / %d", w.Short, w.ShortOfRuntime, w.shortText(), w.normalSeconds())
	}
	if w := film(0, 60); w.Short != nil {
		t.Errorf("没有登记片长就没有可比的, 实际 %v", w.Short)
	}
}

func Test少一截_文字(t *testing.T) {
	w := workQuality{Seconds: 1400, Short: []shortEpisode{{2, 59}, {3, 60}, {7, 599}, {8, 600}, {11, 1210}}}
	if want := "第 2 集少 59 秒，第 3 集少 1 分钟，第 7 集少 10 分钟，第 8 集少 10 分钟，第 11 集少 20 分钟"; w.shortText() != want {
		t.Errorf("应为 %q\n实际 %q", want, w.shortText())
	}
	if w.normalSeconds() != 1400 {
		t.Errorf("正常一集应是中位数, 实际 %d", w.normalSeconds())
	}
	for i := int32(20); i < 25; i++ {
		w.Short = append(w.Short, shortEpisode{i, 50})
	}
	if want := "第 2 集少 59 秒，第 3 集少 1 分钟，第 7 集少 10 分钟，第 8 集少 10 分钟，第 11 集少 20 分钟，第 20 集少 50 秒，还有 4 集"; w.shortText() != want {
		t.Errorf("太多时只列前几集: %q", w.shortText())
	}
	if (workQuality{}).shortText() != "" {
		t.Error("没有少一截时是空串")
	}
}

// 多集的作品可能只量了第一集的画面: 宽高码率取最前面有的那一集, 时长取中位数。只量到时长的不算量过。
func Test量到的数怎么合成一部(t *testing.T) {
	w := workQuality{}
	w.measure([]episodeMeasure{
		{Episode: 1, Seconds: 1000}, {Episode: 2, Width: 1280, Height: 720, BitrateK: 900, SourceBitrateK: 700, Seconds: 1100}, {Episode: 3, Width: 1920, Height: 1080, BitrateK: 9000, Seconds: 1200},
		{Episode: 4, Seconds: 1301},
	})
	if !w.Measured || w.PictureEpisode != 2 || w.Width != 1280 || w.Height != 720 || w.BitrateK != 900 || w.SourceBitrateK != 700 || w.Seconds != 1150 || len(w.Episodes) != 4 {
		t.Errorf("合成得不对: %+v", w)
	}
	for name, episodes := range map[string][]episodeMeasure{"一集都没有": nil, "只有时长": {{Episode: 1, Seconds: 1000}}} {
		w := workQuality{}
		if w.measure(episodes); w.Measured {
			t.Errorf("%s: 不该算量过", name)
		}
	}
	// 片源码率在媒体表里的类型 (里番): 量画面那一行没有, 不能把已经填好的冲掉
	kept := workQuality{SourceBitrateK: 1500}
	if kept.measure([]episodeMeasure{{Episode: 1, Width: 1920, Height: 1080, BitrateK: 5000, Seconds: 1000}}); kept.SourceBitrateK != 1500 {
		t.Errorf("片源码率应保留 1500, 实际 %d", kept.SourceBitrateK)
	}
}

func Test留意的几句(t *testing.T) {
	base := workQuality{Measured: true, Width: 1920, Height: 1080, BitrateK: 5000, Seconds: 1400, RegisteredEpisodes: 1, Episodes: episodesOf(1400)}
	for name, tc := range map[string]struct {
		change func(*workQuality)
		padded int32
		want   []string
	}{
		"没什么要说的":      {func(*workQuality) {}, 0, nil},
		"片源低一点不说":     {func(w *workQuality) { w.SourceBitrateK = 4500 }, 0, nil},
		"垫高了":         {func(w *workQuality) { w.SourceBitrateK = 1499 }, 1499, []string{"片源只有 1,499 k，转码时垫高了。"}},
		"登记的更清楚":      {func(w *workQuality) { w.RegisteredResolution = "2160p" }, 0, []string{"资料里写的是 2160p，实际播放的是 1080p。"}},
		"登记的一样":       {func(w *workQuality) { w.RegisteredResolution = "1080p" }, 0, nil},
		"登记的写法不认识就不比": {func(w *workQuality) { w.RegisteredResolution = "蓝光" }, 0, nil},
		"少了一截":        {func(w *workQuality) { w.Short = []shortEpisode{{3, 100}} }, 0, []string{"第 3 集少 1.7 分钟，可能缺了结尾。"}},
		"有几集没量":       {func(w *workQuality) { w.RegisteredEpisodes = 12 }, 0, []string{"一共 12 集，量过 1 集。"}},
	} {
		w := base
		tc.change(&w)
		if got := w.notes(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: 应为 %q, 实际 %q", name, tc.want, got)
		}
		if got := w.paddedSource(); got != tc.padded {
			t.Errorf("%s: 垫高前的码率应为 %d, 实际 %d", name, tc.padded, got)
		}
	}
	if got := (workQuality{RegisteredEpisodes: 12}).notes(); got != nil {
		t.Errorf("还没量的没有可说的, 实际 %q", got)
	}
}

// 标记跟着当时那个文件走。
func Test标记_文件换过之后(t *testing.T) {
	at := time.Date(2031, 3, 1, 12, 0, 0, 0, time.UTC)
	before, after := at.Add(-time.Hour), at.Add(time.Second)
	low := episodeMeasure{Episode: 1, Width: 1280, Height: 720, BitrateK: 900, Seconds: 1400, MeasuredAt: before}
	fine := episodeMeasure{Episode: 1, Width: 1920, Height: 1080, BitrateK: 5000, Seconds: 1400, MeasuredAt: before}
	when := func(e episodeMeasure, at time.Time) episodeMeasure { e.MeasuredAt = at; return e }
	more := func(first episodeMeasure, rest ...episodeMeasure) []episodeMeasure {
		out := []episodeMeasure{first}
		for i, e := range rest {
			e.Episode = int32(i + 2)
			out = append(out, e)
		}
		return out
	}
	usual := episodeMeasure{Seconds: 1400, MeasuredAt: before}
	cut := episodeMeasure{Seconds: 900, MeasuredAt: before}
	audio := func(k, seconds int32) workQuality {
		return workQuality{Audio: true, Measured: true, BitrateK: k, Seconds: seconds}
	}

	for name, tc := range map[string]struct {
		work     workQuality
		episodes []episodeMeasure
		row      *qualityMarkRow
		want     qualityMark
	}{
		"没标过":           {episodes: more(low), want: markNone},
		"就这样, 文件没换":     {episodes: more(low), row: &qualityMarkRow{Mark: markAccepted, At: at}, want: markAccepted},
		"就这样, 正好同一秒量的":  {episodes: more(when(low, at)), row: &qualityMarkRow{Mark: markAccepted, At: at}, want: markAccepted},
		"就这样, 换了还是低":    {episodes: more(when(low, after)), row: &qualityMarkRow{Mark: markAccepted, At: at}, want: markNone},
		"就这样, 换成好的":     {episodes: more(when(fine, after)), row: &qualityMarkRow{Mark: markAccepted, At: at}, want: markNone},
		"就这样, 追更加了一集":   {episodes: more(low, usual, usual, usual, when(usual, after)), row: &qualityMarkRow{Mark: markAccepted, At: at}, want: markAccepted},
		"就这样, 新加的一集又短了": {episodes: more(low, usual, usual, usual, when(cut, after)), row: &qualityMarkRow{Mark: markAccepted, At: at}, want: markNone},

		"要换源, 还没换":         {episodes: more(low), row: &qualityMarkRow{Mark: markReplace, At: at}, want: markReplace},
		"要换源, 换了还是低":       {episodes: more(when(low, after)), row: &qualityMarkRow{Mark: markReplace, At: at}, want: markReplace},
		"要换源, 换成好的":        {episodes: more(when(fine, after)), row: &qualityMarkRow{Mark: markReplace, At: at}, want: markNone},
		"数字不低也能标, 没换就留着":   {episodes: more(fine), row: &qualityMarkRow{Mark: markReplace, At: at}, want: markReplace},
		"数字不低的, 追更加了一集也留着": {episodes: more(fine, usual, usual, usual, when(usual, after)), row: &qualityMarkRow{Mark: markReplace, At: at}, want: markReplace},
		"要换源, 短的那集补好了": {episodes: more(fine, when(usual, after), usual, usual, usual),
			row: &qualityMarkRow{Mark: markReplace, At: at, Snapshot: &qualitySnapshot{ShortEpisodes: []int32{2}}}, want: markNone},
		"要换源, 短的那集换了还是短": {episodes: more(fine, when(cut, after), usual, usual, usual),
			row: &qualityMarkRow{Mark: markReplace, At: at, Snapshot: &qualitySnapshot{ShortEpisodes: []int32{2}}}, want: markReplace},

		// 音频没有量的时间, 看数字变没变
		"音频, 数字没变":      {work: audio(96, 600), row: &qualityMarkRow{Mark: markAccepted, At: at, Snapshot: &qualitySnapshot{BitrateK: 96, Seconds: 600}}, want: markAccepted},
		"音频, 换了":        {work: audio(64, 600), row: &qualityMarkRow{Mark: markAccepted, At: at, Snapshot: &qualitySnapshot{BitrateK: 96, Seconds: 600}}, want: markNone},
		"音频, 换成好的":      {work: audio(320, 600), row: &qualityMarkRow{Mark: markReplace, At: at, Snapshot: &qualitySnapshot{BitrateK: 96, Seconds: 600}}, want: markNone},
		"音频, 没记当时的数就留着": {work: audio(320, 600), row: &qualityMarkRow{Mark: markReplace, At: at}, want: markReplace},
	} {
		w := tc.work
		if !w.Audio {
			w.measure(tc.episodes)
		}
		w.Marked = tc.row
		if got := w.mark(); got != tc.want {
			t.Errorf("%s: 应为 %s, 实际 %s", name, tc.want, got)
		}
	}
}
