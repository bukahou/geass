package mediatitle

import (
	"testing"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
)

func TestAnime_回落顺序(t *testing.T) {
	cases := []struct {
		name string
		in   *animev1.Anime
		want string
	}{
		{"有中文取中文", &animev1.Anime{TitleCn: "葬送的芙莉莲", TitleJp: "葬送のフリーレン", TitleEn: "Frieren"}, "葬送的芙莉莲"},
		{"只有日文取日文", &animev1.Anime{TitleJp: "葬送のフリーレン", TitleEn: "Frieren"}, "葬送のフリーレン"},
		{"只有英文取英文", &animev1.Anime{TitleEn: "Frieren"}, "Frieren"},
		{"都没有是空串", &animev1.Anime{}, ""},
		{"nil 不崩", nil, ""},
	}
	for _, c := range cases {
		if got := Anime(c.in); got != c.want {
			t.Errorf("%s: 期望 %q, 实际 %q", c.name, c.want, got)
		}
	}
}

func TestDrama_回落顺序(t *testing.T) {
	cases := []struct {
		name string
		in   *dramav1.Drama
		want string
	}{
		{"有中文取中文", &dramav1.Drama{TitleCn: "繁花", TitleOriginal: "Blossoms"}, "繁花"},
		{"只有原名取原名", &dramav1.Drama{TitleOriginal: "Blossoms"}, "Blossoms"},
		{"都没有是空串", &dramav1.Drama{}, ""},
		{"nil 不崩", nil, ""},
	}
	for _, c := range cases {
		if got := Drama(c.in); got != c.want {
			t.Errorf("%s: 期望 %q, 实际 %q", c.name, c.want, got)
		}
	}
}

func TestMovie_回落顺序(t *testing.T) {
	cases := []struct {
		name string
		in   *moviev1.Movie
		want string
	}{
		{"有中文取中文", &moviev1.Movie{TitleCn: "星际穿越", TitleOriginal: "Interstellar"}, "星际穿越"},
		{"只有原名取原名", &moviev1.Movie{TitleOriginal: "Interstellar"}, "Interstellar"},
		{"都没有是空串", &moviev1.Movie{}, ""},
		{"nil 不崩", nil, ""},
	}
	for _, c := range cases {
		if got := Movie(c.in); got != c.want {
			t.Errorf("%s: 期望 %q, 实际 %q", c.name, c.want, got)
		}
	}
}

func TestAV_番号与标题(t *testing.T) {
	cases := []struct {
		name string
		in   *avv1.AV
		want string
	}{
		{"番号加标题", &avv1.AV{Code: "ABC-001", Title: "标题"}, "ABC-001 标题"},
		{"只有番号", &avv1.AV{Code: "ABC-001"}, "ABC-001"},
		{"只有标题不留前导空格", &avv1.AV{Title: "标题"}, "标题"},
		{"都没有是空串", &avv1.AV{}, ""},
		{"nil 不崩", nil, ""},
	}
	for _, c := range cases {
		if got := AV(c.in); got != c.want {
			t.Errorf("%s: 期望 %q, 实际 %q", c.name, c.want, got)
		}
	}
}
