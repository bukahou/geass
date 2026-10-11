package browse

import (
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 下游 lyrics_format 可能是空串 (老数据) —— 客户端必须永远拿到 lrc / plain / none 三值之一。
func TestLyricsFormat(t *testing.T) {
	cases := []struct {
		format, lyrics string
		want           api.SongLyricsFormat
	}{
		{"lrc", "[00:01.00] a", api.SongLyricsFormatLrc},
		{"plain", "a", api.SongLyricsFormatPlain},
		{"", "a", api.SongLyricsFormatPlain},
		{"lrc", "", api.SongLyricsFormatNone},
		{"none", "", api.SongLyricsFormatNone},
	}
	for _, c := range cases {
		if got := lyricsFormat(c.format, c.lyrics); got != c.want {
			t.Errorf("lyricsFormat(%q, %q) = %s, want %s", c.format, c.lyrics, got, c.want)
		}
	}
}
