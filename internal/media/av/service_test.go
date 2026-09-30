package av

import (
	"reflect"
	"testing"

	"github.com/bukahou/geass/internal/media/shared"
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

// 合演拆分是本模块的领域规则 —— 浏览页"神木麗 48"点进去必须恰好 48 部 (与 ListByActress 同口径)。
// 用例取自实测写法: 逗号后带空格。
func TestAggregateActressCounts(t *testing.T) {
	rows := []ActressRowCount{
		{Actress: "凪ひかる", Count: 20},
		{Actress: "鷲尾めい, 凪ひかる", Count: 5}, // 合演: 两人各记 5
		{Actress: "鷲尾めい", Count: 5},
		{Actress: " 佐山愛 ,", Count: 3},     // 两侧空白与空段不产生"空名"主演
		{Actress: "佐山愛, 佐山愛", Count: 1}, // 同一原串重复的名字只记一次
		{Actress: "JULIA", Count: 10},
	}
	want := []ActressCount{
		{Name: "凪ひかる", Count: 25},
		{Name: "JULIA", Count: 10},
		{Name: "鷲尾めい", Count: 10}, // 与 JULIA 同数 → 按名字升序 (全序, 两次调用顺序一致)
		{Name: "佐山愛", Count: 4},
	}
	if got := aggregateActressCounts(rows, 0); !reflect.DeepEqual(got, want) {
		t.Fatalf("拆分 / 计数 / 排序不符\ngot  %v\nwant %v", got, want)
	}
	if got := aggregateActressCounts(rows, 2); !reflect.DeepEqual(got, want[:2]) {
		t.Fatalf("limit 截断不符\ngot  %v\nwant %v", got, want[:2])
	}
}
