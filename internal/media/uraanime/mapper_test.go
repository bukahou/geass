package uraanime

import "testing"

// FANZA 抓取的简介带字面 <br>, 输出时必须变成换行, ⛔ 不能让前端看到标签。
func TestPlainDescription(t *testing.T) {
	cases := map[string]string{
		"一行<br>二行":        "一行\n二行",
		"a<br/>b<BR />c":  "a\nb\nc",
		"无标签":             "无标签",
		"":                "",
		"「宮島桜」<br><br>への": "「宮島桜」\n\nへの",
	}
	for in, want := range cases {
		if got := plainDescription(in); got != want {
			t.Errorf("plainDescription(%q) = %q, want %q", in, got, want)
		}
	}
}
