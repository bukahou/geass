package shared

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// 发布日不可靠的类型, 卡片从哪条路来都不带年份与日期; 对照: 可靠的类型照带。
func Test发布日不可靠的类型_卡片不带年份与日期(t *testing.T) {
	day := timestamppb.New(time.Date(2020, 5, 1, 0, 0, 0, 0, SiteZone))
	for _, c := range []struct {
		name  string
		card  api.MediaCard
		dated bool
	}{
		{"短剧: 浏览", CardFromClip(&clipv1.Clip{Id: 1, ReleaseDate: day}), false},
		{"短剧: 历史", CardFromHistoryInfo(api.MediaTypeClip, 1, &historyv1.MediaInfo{ReleaseDate: day}), false},
		{"短剧: 收藏", CardFromFavoriteInfo(api.MediaTypeClip, 1, &favoritev1.MediaInfo{ReleaseDate: day}), false},
		{"3D: 浏览", CardFromThreed(&threedv1.Threed{Id: 1, ReleaseDate: day}), true},
		{"3D: 历史", CardFromHistoryInfo(api.MediaTypeThreed, 1, &historyv1.MediaInfo{ReleaseDate: day}), true},
	} {
		if got := c.card.Year != nil; got != c.dated {
			t.Errorf("%s: 带年份应为 %v, 实际 %v", c.name, c.dated, got)
		}
		if got := c.card.ReleaseDate != nil; got != c.dated {
			t.Errorf("%s: 带日期应为 %v, 实际 %v", c.name, c.dated, got)
		}
	}
}
