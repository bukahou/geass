// Package cardmeta 决定各类型媒体卡片的【副标题字段】—— 发行日、评分、总集数、是否完结、片长:
// 哪个类型给哪几项、各取自完整对象的哪一列、单位怎么换。
//
// 网关的浏览卡片 (gateway/v2/shared 的 CardFromXxx) 与个人层服务的作品补全
// (mediaclient → history / favorite 的 MediaInfo → 「我的」里的卡) 都从这里取。
// 两处各写一份时, 同一部作品在浏览与收藏里会出现两种副标题。
//
// 约定: 数值零值 = 没有 (网关映射时省略); IsCompleted 为 nil = 该类型不给这项 ——
// 它是唯一用 nil 区分的, 因为 false (连载中) 本身是有意义的值。
// 年份与日期的格式 (按站点时区取) 不在这里, 在网关; 这里只给原始的发行日时刻。
package cardmeta

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
)

// Meta 是一张卡片的副标题字段。
type Meta struct {
	// ReleaseDate 发行日的时刻; nil = 没有。
	ReleaseDate *timestamppb.Timestamp
	// Rating 评分 0–10; 0 = 没有 (站内没有 0 分作品)。
	Rating float64
	// TotalEpisodes 总集数; 0 = 没有或该类型不给。
	TotalEpisodes int32
	// IsCompleted 作品是否完结; nil = 该类型不给。
	IsCompleted *bool
	// DurationSeconds 片长 (秒); 0 = 没有或该类型不给。
	DurationSeconds int32
}

// Anime 动画: 发行日、评分、总集数、是否完结。
func Anime(a *animev1.Anime) Meta {
	if a == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   a.GetReleaseDate(),
		Rating:        a.GetRating(),
		TotalEpisodes: a.GetTotalEpisodes(),
		IsCompleted:   boolPtr(a.GetIsCompleted()),
	}
}

// Drama 剧集: 发行日、评分、总集数、是否完结。
func Drama(d *dramav1.Drama) Meta {
	if d == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   d.GetReleaseDate(),
		Rating:        d.GetRating(),
		TotalEpisodes: d.GetTotalEpisodes(),
		IsCompleted:   boolPtr(d.GetIsCompleted()),
	}
}

// Movie 电影: 发行日、评分、片长。
//
// ⚠️ runtime 是【分钟】(DB 与 proto 都是), 卡片的 durationSeconds 是【秒】—— 这里换算。
// 统一用秒是为了客户端不必按类型记单位。
func Movie(m *moviev1.Movie) Meta {
	if m == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:     m.GetReleaseDate(),
		Rating:          m.GetRating(),
		DurationSeconds: m.GetRuntime() * 60,
	}
}

// AV: 发行日、片长 (duration 是分钟, 换算成秒)。
func AV(a *avv1.AV) Meta {
	if a == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:     a.GetReleaseDate(),
		DurationSeconds: a.GetDuration() * 60,
	}
}

// UraAnime 里番: 发行日、片长 (duration 是分钟, 换算成秒)。
//
// ⛔ 不给 TotalEpisodes —— 里番表没有总集数这一列。
// ⚠️ volume 是【第几卷】, TotalEpisodes 是【共几集】, 一个序号一个总数, ⛔ 不能拿来顶替:
// 映过去界面会显示 "看到 EP 01 / 3" 而那个 3 是第三卷。省略是安全的, 客户端只在有值时显示。
func UraAnime(u *uraanimev1.UraAnime) Meta {
	if u == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:     u.GetReleaseDate(),
		DurationSeconds: u.GetDuration() * 60,
	}
}

// Threed 3D: 发行日、总集数。
func Threed(t *threedv1.Threed) Meta {
	if t == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   t.GetReleaseDate(),
		TotalEpisodes: t.GetTotalEpisodes(),
	}
}

// Clip 短剧: 发行日、总集数。
func Clip(c *clipv1.Clip) Meta {
	if c == nil {
		return Meta{}
	}
	return Meta{
		ReleaseDate:   c.GetReleaseDate(),
		TotalEpisodes: c.GetTotalEpisodes(),
	}
}

func boolPtr(v bool) *bool { return &v }
