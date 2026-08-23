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
