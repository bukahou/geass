package av

import (
	"reflect"
	"testing"

	"github.com/bukahou/geass-v3/internal/media/shared"
)

// 剧照路径约定 <folder>stills/jp-{1..N}.jpg 是脚本 (写) 与这里 (读) 的唯一契约,
// 任何一方改了格式另一方就静默失效 —— 用测试把格式钉死。
func TestStillURLs(t *testing.T) {
	b := shared.NewURLBuilder("https://cdn.example.com")
	folder := "/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/"

	t.Run("按张数展开且从 1 起编号", func(t *testing.T) {
		got := stillURLs(b, folder, 3)
		want := []string{
			"https://cdn.example.com/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/stills/jp-1.jpg",
			"https://cdn.example.com/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/stills/jp-2.jpg",
			"https://cdn.example.com/videos/video_hls/Sayama-Ai-PPPD-513-01/season01/stills/jp-3.jpg",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v\nwant %v", got, want)
		}
	})

	t.Run("无剧照返回空切片而非 nil (契约层要稳定输出 [])", func(t *testing.T) {
		for _, n := range []int32{0, -1} {
			got := stillURLs(b, folder, n)
			if got == nil || len(got) != 0 {
				t.Fatalf("count=%d: got %#v, want 空切片", n, got)
			}
		}
	})

	t.Run("folder 为空时不产出半截 URL", func(t *testing.T) {
		if got := stillURLs(b, "", 5); len(got) != 0 {
			t.Fatalf("got %v, want 空", got)
		}
	})
}
