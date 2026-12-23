package mediatype

import (
	"strings"
	"testing"
)

const usageHeader = `package sample

import (
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/mediatype"
)

`

// 扫描规则本身: 每一种写法该报什么、不该报什么。
func TestUsageRules(t *testing.T) {
	names := loadTypeConstants(t)
	types := []string{Anime, Drama, Movie, Album, Song, AV, UraAnime, Threed, Clip, Voice}
	cases := map[string]struct {
		code string
		want []string // 每条问题里要有的片段, 顺序相同; 空 = 没有问题
	}{
		"switch 少一类": {`func pick(mt api.MediaType) {
	//mediatype:except drama movie album song av ura_anime threed clip -- 试
	switch mt {
	case api.MediaTypeAnime:
	}
}`, []string{"没有处理 voice"}},
		"switch 处理全了": {`func pick(mt string) {
	//mediatype:except drama movie album song threed clip voice -- 试
	switch mt {
	case mediatype.Anime, mediatype.AV:
	case mediatype.UraAnime:
	}
}`, nil},
		"条件写在 case 里": {`func pick(mt api.MediaType, ok bool) {
	//mediatype:except drama movie album song av ura_anime threed clip voice -- 试
	switch {
	case mt == api.MediaTypeAnime && ok:
	}
}`, nil},
		"map 少一类": {`//mediatype:except drama movie album song av ura_anime threed voice -- 试
var table = map[string]int{mediatype.Anime: 1}`, []string{"没有处理 clip"}},
		"切片里每行一个结构体": {`var table = []struct {
	Type string
	N    int
}{
	{Type: mediatype.Anime, N: 1},
	{Type: mediatype.Drama, N: 2},
}`, []string{"没有处理 movie", "没有处理 album", "没有处理 song", "没有处理 av", "没有处理 ura_anime", "没有处理 threed", "没有处理 clip", "没有处理 voice"}},
		"写成字符串的 case": {`func pick(mt string) {
	//mediatype:except drama movie album song av threed clip voice -- 试
	switch mt {
	case mediatype.Anime:
	case "ura_anime":
	}
}`, []string{"类型名写成了字符串 ura_anime"}},
		"对外名写成字符串也算": {`func pick(mt string) bool { return mt == "uraanime" }`, []string{"类型名写成了字符串 ura_anime"}},
		"名单过期": {`//mediatype:except anime drama movie album song av ura_anime threed clip voice -- 试
var table = map[string]int{mediatype.Anime: 1}`, []string{"anime 已经处理了"}},
		"没写原因": {`//mediatype:except drama movie album song av ura_anime threed clip voice
var table = map[string]int{mediatype.Anime: 1}`, []string{"没有写原因"}},
		"名单里有不认识的": {`//mediatype:except podcast drama movie album song av ura_anime threed clip voice -- 试
var table = map[string]int{mediatype.Anime: 1}`, []string{"podcast 不是登记过的类型名"}},
		"只写特例的登记表": {`//mediatype:overrides -- 其余按默认
var table = map[string]int{mediatype.Voice: 1}`, nil},
		"switch 不能只写特例": {`func pick(mt string) {
	//mediatype:overrides -- 试
	switch mt {
	case mediatype.Anime:
	}
}`, []string{"switch 不能用"}},
		"与类型无关的字符串": {`var labels = map[string]string{"title": "标题"}

func pick(field string) bool { return field == "title" }`, nil},
	}
	for name, c := range cases {
		src := parseSource(t, names, "sample.go", usageHeader+c.code+"\n")
		var got []string
		for _, use := range src.usages() {
			got = append(got, src.check(use, types)...)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: 应报 %d 条, 实际 %q", name, len(c.want), got)
			continue
		}
		for i, want := range c.want {
			if !strings.Contains(got[i], want) {
				t.Errorf("%s: 第 %d 条应含 %q, 实际 %q", name, i+1, want, got[i])
			}
		}
	}
}
