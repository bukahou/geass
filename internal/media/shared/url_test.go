package shared

import "testing"

func TestBuildFolderFileURL(t *testing.T) {
	b := NewURLBuilder("https://cdn.example.com/")

	cases := []struct {
		name, folder, file, want string
	}{
		{"标准文件夹 + 子目录文件", "/videos/video_hls/X/season01/", "stills/jp-3.jpg", "https://cdn.example.com/videos/video_hls/X/season01/stills/jp-3.jpg"},
		{"文件夹缺前后斜杠时补齐", "videos/video_hls/X/season01", "stills/jp-1.jpg", "https://cdn.example.com/videos/video_hls/X/season01/stills/jp-1.jpg"},
		{"文件带前导斜杠不产生双斜杠", "/a/b/", "/c.jpg", "https://cdn.example.com/a/b/c.jpg"},
		{"folder 为空返回空", "", "x.jpg", ""},
		{"file 为空返回空", "/a/", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := b.BuildFolderFileURL(c.folder, c.file); got != c.want {
				t.Fatalf("BuildFolderFileURL(%q, %q) = %q, want %q", c.folder, c.file, got, c.want)
			}
		})
	}
}

// 契约层 (proto repeated → JSON array) 要求空列表稳定输出 [] 而非 null,
// 且各资源的文件名模板差异只能通过 pattern 参数体现。
func TestBuildStillURLs(t *testing.T) {
	b := NewURLBuilder("https://cdn.example.com")
	const folder = "/videos/drama_hls/liangjian_/season01/"

	t.Run("按张数展开且从 1 起编号", func(t *testing.T) {
		got := b.BuildStillURLs(folder, "stills/%d.jpg", 3)
		want := []string{
			"https://cdn.example.com/videos/drama_hls/liangjian_/season01/stills/1.jpg",
			"https://cdn.example.com/videos/drama_hls/liangjian_/season01/stills/2.jpg",
			"https://cdn.example.com/videos/drama_hls/liangjian_/season01/stills/3.jpg",
		}
		if len(got) != len(want) {
			t.Fatalf("长度 %d, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("pattern 决定文件名差异 (av 带 jp- 前缀)", func(t *testing.T) {
		got := b.BuildStillURLs(folder, "stills/jp-%d.jpg", 1)
		want := "https://cdn.example.com/videos/drama_hls/liangjian_/season01/stills/jp-1.jpg"
		if len(got) != 1 || got[0] != want {
			t.Fatalf("got %v, want [%q]", got, want)
		}
	})

	t.Run("缺参数一律返回空切片而非 nil", func(t *testing.T) {
		cases := map[string][]string{
			"count=0":    b.BuildStillURLs(folder, "stills/%d.jpg", 0),
			"count 为负":   b.BuildStillURLs(folder, "stills/%d.jpg", -1),
			"folder 为空":  b.BuildStillURLs("", "stills/%d.jpg", 5),
			"pattern 为空": b.BuildStillURLs(folder, "", 5),
		}
		for name, got := range cases {
			if got == nil || len(got) != 0 {
				t.Fatalf("%s: got %#v, want 非 nil 空切片", name, got)
			}
		}
	})
}
