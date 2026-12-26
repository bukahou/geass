package me

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	historyv1 "github.com/bukahou/geass/gen/history/v1"
	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/cardmeta"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// 发行日 2019-12-17 JST (库里存 JST 当天 00:00 = UTC 前一天 15:00)。
var released = timestamppb.New(time.Date(2019, 12, 16, 15, 0, 0, 0, time.UTC))

// 一个类型的完整对象在两条路径上的样子:
// 浏览卡片 (shared.CardFromXxx) 与下游作品补全取的副标题字段 (cardmeta.Xxx, mediaclient 用的就是它)。
type cardCase struct {
	name       string
	downstream string // history / favorite 表里的 media_type 写法
	browse     api.MediaCard
	meta       cardmeta.Meta
}

func cardCases() []cardCase {
	anime := &animev1.Anime{Id: 810065, TitleCn: "动画", CoverUrl: "https://cdn/a.jpg",
		Rating: 7.4, TotalEpisodes: 64, IsCompleted: true, ReleaseDate: released}
	ongoing := &animev1.Anime{Id: 810066, TitleCn: "连载中", CoverUrl: "https://cdn/a2.jpg",
		TotalEpisodes: 12, ReleaseDate: released}
	drama := &dramav1.Drama{Id: 20001, TitleCn: "剧集", CoverUrl: "https://cdn/d.jpg", BackdropUrl: "https://cdn/d-b.jpg",
		Rating: 8.1, TotalEpisodes: 30, IsCompleted: true, EpisodeRuntime: 45, ReleaseDate: released}
	movie := &moviev1.Movie{Id: 30046, TitleCn: "电影", CoverUrl: "https://cdn/m.jpg", BackdropUrl: "https://cdn/m-b.jpg",
		Rating: 8.6, Runtime: 169, ReleaseDate: released}
	av := &avv1.AV{Id: 40001, Code: "ABC-123", Title: "标题", CoverUrl: "https://cdn/v.jpg", BackdropUrl: "https://cdn/v-1.jpg",
		Actress: "甲, 乙, 丙, 丁", Maker: "S1", Duration: 120, ReleaseDate: released}
	ura := &uraanimev1.UraAnime{Id: 50001, TitleJp: "里番", CoverUrl: "https://cdn/u.jpg", BackdropUrl: "https://cdn/u-1.jpg",
		Maker: "制作", Volume: 3, Duration: 25, ReleaseDate: released}
	threed := &threedv1.Threed{Id: 60001, Title: "3D", CoverUrl: "https://cdn/t.jpg", Studio: "社团", TotalEpisodes: 4, Volume: 2, ReleaseDate: released}
	clip := &clipv1.Clip{Id: 70001, Title: "短剧", CoverUrl: "https://cdn/c.jpg", Actors: "某人", TotalEpisodes: 12, ReleaseDate: released}
	voice := &voicev1.Voice{Id: 604, Title: "第一夜", Author: "小烟、小琳", DurationSec: 1834, Series: "夜话", EpisodeNo: 2,
		Studio: "步非烟", Season: 3, VoiceType: "audio_drama", Description: "简介全文"}
	single := &voicev1.Voice{Id: 605, Title: "单篇", Author: "某人", DurationSec: 300, VoiceType: "hanmai"}
	return []cardCase{
		{"anime", "anime", shared.CardFromAnime(anime), cardmeta.Anime(anime)},
		{"anime 连载中", "anime", shared.CardFromAnime(ongoing), cardmeta.Anime(ongoing)},
		{"drama", "drama", shared.CardFromDrama(drama), cardmeta.Drama(drama)},
		{"movie", "movie", shared.CardFromMovie(movie), cardmeta.Movie(movie)},
		{"av", "av", shared.CardFromAV(av), cardmeta.AV(av)},
		{"ura_anime", "ura_anime", shared.CardFromUraAnime(ura), cardmeta.UraAnime(ura)},
		{"threed", "threed", shared.CardFromThreed(threed), cardmeta.Threed(threed)},
		{"clip", "clip", shared.CardFromClip(clip), cardmeta.Clip(clip)},
		{"voice", "voice", shared.CardFromVoice(voice), cardmeta.Voice(voice)},
		{"voice 单篇", "voice", shared.CardFromVoice(single), cardmeta.Voice(single)},
	}
}

func strOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// historyInfoOf / favoriteInfoOf 照下游 mapper 的做法把补全信息装进 proto
// (下游 mapper 一项不漏的透传由 internal/history 与 internal/favorite 的测试钉住)。
func historyInfoOf(c cardCase) *historyv1.MediaInfo {
	return &historyv1.MediaInfo{
		Id: c.browse.MediaId, Title: c.browse.Title, CoverUrl: c.browse.CoverUrl,
		MediaType: c.downstream, BackdropUrl: strOf(c.browse.BackdropUrl),
		ReleaseDate: c.meta.ReleaseDate, Rating: c.meta.Rating, TotalEpisodes: c.meta.TotalEpisodes,
		IsCompleted: c.meta.IsCompleted, DurationSeconds: c.meta.DurationSeconds,
		Code: c.meta.Code, WorkTitle: c.meta.WorkTitle, Cast: c.meta.Cast, CastCount: c.meta.CastCount,
		Maker: c.meta.Maker, Volume: c.meta.Volume, Series: c.meta.Series,
		Author: c.meta.Author, EpisodeNo: c.meta.EpisodeNo, SeasonNo: c.meta.SeasonNo,
		VoiceType: c.meta.VoiceType, Description: c.meta.Description,
	}
}

func favoriteInfoOf(c cardCase) *favoritev1.MediaInfo {
	return &favoritev1.MediaInfo{
		Id: c.browse.MediaId, Title: c.browse.Title, CoverUrl: c.browse.CoverUrl,
		MediaType: c.downstream, BackdropUrl: strOf(c.browse.BackdropUrl),
		ReleaseDate: c.meta.ReleaseDate, Rating: c.meta.Rating, TotalEpisodes: c.meta.TotalEpisodes,
		IsCompleted: c.meta.IsCompleted, DurationSeconds: c.meta.DurationSeconds,
		Code: c.meta.Code, WorkTitle: c.meta.WorkTitle, Cast: c.meta.Cast, CastCount: c.meta.CastCount,
		Maker: c.meta.Maker, Volume: c.meta.Volume, Series: c.meta.Series,
		Author: c.meta.Author, EpisodeNo: c.meta.EpisodeNo, SeasonNo: c.meta.SeasonNo,
		VoiceType: c.meta.VoiceType, Description: c.meta.Description,
	}
}

// ⭐ 「我的」里的卡 (历史 / 接着看 / 收藏) 与浏览卡片逐类型完全一致 —— 副标题字段多一项少一项都算错。
// 两条路径共用 cardmeta (哪类型给哪几项) 与 shared.applyMeta (零值省略、日期按 JST);
// 这条守的是中间的搬运: 网关把下游 MediaInfo 的每一项都读到了卡上。
func Test我的卡片_与浏览卡片逐类型一致(t *testing.T) {
	for _, c := range cardCases() {
		t.Run(c.name, func(t *testing.T) {
			s, ok := playStateOf(&historyv1.HistoryItem{
				MediaType: c.downstream, MediaId: c.browse.MediaId, MediaInfo: historyInfoOf(c),
			})
			if !ok || s.Card == nil {
				t.Fatalf("历史条目应带卡, ok=%v card=%v", ok, s.Card)
			}
			if !reflect.DeepEqual(*s.Card, c.browse) {
				t.Errorf("历史的卡与浏览卡片不一致:\n 浏览 %s\n 历史 %s", cardString(c.browse), cardString(*s.Card))
			}

			f, ok := cardFromFavorite(&favoritev1.FavoriteItem{
				MediaType: c.downstream, MediaId: c.browse.MediaId, MediaInfo: favoriteInfoOf(c),
			})
			if !ok {
				t.Fatal("收藏条目不应被跳过")
			}
			if !reflect.DeepEqual(f, c.browse) {
				t.Errorf("收藏的卡与浏览卡片不一致:\n 浏览 %s\n 收藏 %s", cardString(c.browse), cardString(f))
			}
		})
	}
}

// 对照: 上一条若因两边都没有字段而「一致」, 等于什么也没测 —— 这里钉住具体的值。
func Test我的卡片_副标题字段的值(t *testing.T) {
	byName := map[string]api.MediaCard{}
	for _, c := range cardCases() {
		card, _ := cardFromFavorite(&favoritev1.FavoriteItem{
			MediaType: c.downstream, MediaId: c.browse.MediaId, MediaInfo: favoriteInfoOf(c),
		})
		byName[c.name] = card
	}
	type want struct {
		year, total, duration int     // 0 = 应省略
		date                  string  // 空 = 应省略
		rating                float64 // 0 = 应省略
		completed             *bool   // nil = 应省略
	}
	yes, no := true, false
	cases := map[string]want{
		"anime":     {year: 2019, date: "2019-12-17", rating: 7.4, total: 64, completed: &yes},
		"anime 连载中": {year: 2019, date: "2019-12-17", total: 12, completed: &no},
		"drama":     {year: 2019, date: "2019-12-17", rating: 8.1, total: 30, completed: &yes},
		"movie":     {year: 2019, date: "2019-12-17", rating: 8.6, duration: 169 * 60},
		"av":        {year: 2019, date: "2019-12-17", duration: 120 * 60},
		"ura_anime": {year: 2019, date: "2019-12-17", duration: 25 * 60},
		"threed":    {year: 2019, date: "2019-12-17", total: 4},
		"clip":      {total: 12}, // 发布日不可靠, 不给年份与日期
	}
	for name, w := range cases {
		got, ok := byName[name]
		if !ok {
			t.Fatalf("%s: 夹具里没有这一类", name)
		}
		if !sameInt(got.Year, w.year) || !sameInt(got.TotalEpisodes, w.total) || !sameInt(got.DurationSeconds, w.duration) {
			t.Errorf("%s: year/totalEpisodes/durationSeconds 不对: %s", name, cardString(got))
		}
		if (w.date == "") != (got.ReleaseDate == nil) || (got.ReleaseDate != nil && *got.ReleaseDate != w.date) {
			t.Errorf("%s: releaseDate 应为 %q: %s", name, w.date, cardString(got))
		}
		if (w.rating == 0) != (got.Rating == nil) || (got.Rating != nil && *got.Rating != w.rating) {
			t.Errorf("%s: rating 应为 %v: %s", name, w.rating, cardString(got))
		}
		if (w.completed == nil) != (got.IsCompleted == nil) || (got.IsCompleted != nil && *got.IsCompleted != *w.completed) {
			t.Errorf("%s: isCompleted 不对: %s", name, cardString(got))
		}
	}
}

func sameInt(got *int, want int) bool {
	if want == 0 {
		return got == nil
	}
	return got != nil && *got == want
}

func cardString(c api.MediaCard) string {
	return fmt.Sprintf("{type=%s title=%s year=%s date=%s rating=%s total=%s completed=%s duration=%s backdrop=%s "+
		"code=%s work=%s cast=%s castCount=%s maker=%s volume=%s series=%s "+
		"author=%s ep=%s season=%s voiceType=%s desc=%s}",
		c.MediaType, c.Title, show(c.Year), show(c.ReleaseDate), show(c.Rating), show(c.TotalEpisodes),
		show(c.IsCompleted), show(c.DurationSeconds), show(c.BackdropUrl),
		show(c.Code), show(c.WorkTitle), show(c.Cast), show(c.CastCount), show(c.Maker), show(c.Volume), show(c.Series),
		show(c.Author), show(c.EpisodeNo), show(c.SeasonNo), show(c.VoiceType), show(c.Description))
}

// show 把可选字段打印成值, 省略的打印成 "-"。
func show[T any](p *T) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprint(*p)
}

// 「看过」一条带剩余秒数: 照 history 给的搬, 时长未知时缺失。
func Test播放状态_剩余秒数照下游给(t *testing.T) {
	left := int32(840)
	s, _ := playStateOf(&historyv1.HistoryItem{MediaType: "anime", MediaId: 1, WatchDuration: 600, TotalDuration: 1500, RemainingSeconds: &left})
	if s.RemainingSeconds == nil || *s.RemainingSeconds != 840 {
		t.Errorf("应照下游给 840 (⛔ 网关不用时长减位置重算), 实际 %v", s.RemainingSeconds)
	}
	if s, _ := playStateOf(&historyv1.HistoryItem{MediaType: "anime", MediaId: 1, WatchDuration: 600}); s.RemainingSeconds != nil {
		t.Errorf("时长未知, 不该给, 实际 %d", *s.RemainingSeconds)
	}
}
