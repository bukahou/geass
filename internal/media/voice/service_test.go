package voice

import (
	"testing"

	"github.com/bukahou/geass/internal/media/shared"
)

// 播放地址只认 hls; 其它格式给空串而不是猜一个 01.mp4 (点了没声音比没有播放按钮更难排查)。
func Test播放地址_只认hls(t *testing.T) {
	s := &service{urlBuilder: shared.NewURLBuilder("https://cdn.example.invalid")}
	got := s.buildURL(&Voice{MediaFolder: "/videos/voice_hls/dianhua_ntr/", MediaFormat: "hls"})
	if want := "https://cdn.example.invalid/videos/voice_hls/dianhua_ntr/index.m3u8"; got != want {
		t.Fatalf("hls 地址应为 %s, 实际 %s", want, got)
	}
	if got := s.buildURL(&Voice{MediaFolder: "/videos/voice_hls/x/", MediaFormat: "mp3"}); got != "" {
		t.Fatalf("mp3 尚无文件名约定, 应返回空串, 实际 %s", got)
	}
}

// ⛔ 任何查询都不读指纹 (单行约 115KB)。
func Test仓储_不读指纹列(t *testing.T) {
	if len(omitColumns) != 1 || omitColumns[0] != "audio_fingerprint" {
		t.Fatalf("omitColumns 应只含 audio_fingerprint, 实际 %v", omitColumns)
	}
}
