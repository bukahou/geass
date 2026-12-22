package mediaurl

import "testing"

func TestBuildCoverURL(t *testing.T) {
	for _, tc := range []struct{ name, base, path, want string }{
		{"没有封面", "https://cdn.example.com", "", ""},
		{"带前导斜杠", "https://cdn.example.com", "/a/cover.jpg", "https://cdn.example.com/a/cover.jpg"},
		{"不带前导斜杠", "https://cdn.example.com", "a/cover.jpg", "https://cdn.example.com/a/cover.jpg"},
		{"地址末尾带斜杠", "https://cdn.example.com/", "/a/cover.jpg", "https://cdn.example.com/a/cover.jpg"},
		{"已是完整地址", "https://cdn.example.com", "https://img.example.org/x.jpg", "https://img.example.org/x.jpg"},
	} {
		if got := BuildCoverURL(tc.base, tc.path); got != tc.want {
			t.Errorf("%s: 得到 %q, 期望 %q", tc.name, got, tc.want)
		}
	}
}
