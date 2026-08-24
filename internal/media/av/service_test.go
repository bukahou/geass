package av

import (
	"reflect"
	"testing"

	"github.com/bukahou/geass-v3/internal/media/shared"
)

// 剧照文件名模板是转码脚本 (写) 与后端 (读) 之间的唯一契约, 任何一方改了格式
// 另一方就静默失效 —— 把 av 的模板钉死在测试里。拼接与边界行为的通用测试在
// internal/media/shared/url_test.go。
func TestAvStillPattern(t *testing.T) {
	b := shared.NewURLBuilder("https://cdn.example.com")
	folder := "/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/"

	got := b.BuildStillURLs(folder, stillPattern, 2)
	want := []string{
		"https://cdn.example.com/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/stills/jp-1.jpg",
		"https://cdn.example.com/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/stills/jp-2.jpg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("av 剧照 URL 与脚本约定不符\ngot  %v\nwant %v", got, want)
	}
}
