package mediaclient

import (
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
	"github.com/bukahou/geass/internal/cardmeta"
)

// 历史 / 收藏 / 日记里的标题与浏览卡片同一条回落规则 (mediatitle): 动画中文优先。
func Test补全_动画标题中文优先(t *testing.T) {
	got := animeToInfo(&animev1.Anime{Id: 1, TitleCn: "葬送的芙莉莲", TitleJp: "葬送のフリーレン"})
	if got.Title != "葬送的芙莉莲" {
		t.Fatalf("有中文名时应取中文名, 实际 %q", got.Title)
	}
	if got := animeToInfo(&animev1.Anime{Id: 2, TitleJp: "葬送のフリーレン"}); got.Title != "葬送のフリーレン" {
		t.Fatalf("没有中文名时回落日文名, 实际 %q", got.Title)
	}
}

// movie / drama 带横版剧照, 其余类型不带。
func Test补全_电影剧集带横版剧照(t *testing.T) {
	m := movieToInfo(&moviev1.Movie{Id: 1, TitleOriginal: "Interstellar", BackdropUrl: "https://cdn/m/backdrop.jpg"})
	if m.BackdropURL != "https://cdn/m/backdrop.jpg" || m.Title != "Interstellar" {
		t.Fatalf("电影: 横版剧照应透传、无中文名回落原名, 实际 %+v", m)
	}
	d := dramav1.Drama{Id: 2, TitleCn: "繁花", BackdropUrl: "https://cdn/d/backdrop.jpg"}
	if got := dramaToInfo(&d); got.BackdropURL != "https://cdn/d/backdrop.jpg" {
		t.Fatalf("剧集: 横版剧照应透传, 实际 %+v", got)
	}
	if a := animeToInfo(&animev1.Anime{Id: 3, TitleCn: "x"}); a.BackdropURL != "" {
		t.Fatalf("动画没有横版剧照, 实际 %q", a.BackdropURL)
	}
}

// 发行日 2019-12-17 (JST 当天 00:00 = UTC 前一天 15:00), 与库里的存法一致。
var releasedAt = timestamppb.New(time.Date(2019, 12, 16, 15, 0, 0, 0, time.UTC))

func boolRef(v bool) *bool { return &v }

// sameMeta 逐项比较; 发行日按 proto 值比较, IsCompleted 区分 nil 与 false。
func sameMeta(got, want cardmeta.Meta) bool {
	if !proto.Equal(got.ReleaseDate, want.ReleaseDate) {
		return false
	}
	if (got.IsCompleted == nil) != (want.IsCompleted == nil) {
		return false
	}
	if got.IsCompleted != nil && *got.IsCompleted != *want.IsCompleted {
		return false
	}
	return got.Rating == want.Rating && got.TotalEpisodes == want.TotalEpisodes &&
		got.DurationSeconds == want.DurationSeconds
}

// ⭐ 历史 / 收藏里的卡片副标题字段逐类型与浏览卡片一致 (契约 MediaCard 各字段的「适用类型」):
// anime / drama: 年份 · 评分 · 总集数 · 是否完结; movie: 年份 · 评分 · 片长;
// av / ura_anime: 年份 · 片长; threed / clip: 年份 · 总集数。
// 夹具把每个类型的完整对象都填满, 断言的是【只】取了该取的几项 (多给、少给都算错)。
func Test补全_各类型副标题字段(t *testing.T) {
	cases := []struct {
		name     string
		info     *MediaInfo
		wantType string
		want     cardmeta.Meta
	}{
		{"anime", animeToInfo(&animev1.Anime{
			Id: 810065, TitleCn: "x", Rating: 7.4, TotalEpisodes: 64, IsCompleted: true, ReleaseDate: releasedAt,
		}), "anime", cardmeta.Meta{ReleaseDate: releasedAt, Rating: 7.4, TotalEpisodes: 64, IsCompleted: boolRef(true)}},
		// 连载中: false 也要带出来 (是有值, 不是没有)。
		{"anime 连载中", animeToInfo(&animev1.Anime{
			Id: 1, TitleCn: "x", TotalEpisodes: 12, IsCompleted: false, ReleaseDate: releasedAt,
		}), "anime", cardmeta.Meta{ReleaseDate: releasedAt, TotalEpisodes: 12, IsCompleted: boolRef(false)}},
		{"drama", dramaToInfo(&dramav1.Drama{
			Id: 2, TitleCn: "x", Rating: 8.1, TotalEpisodes: 30, IsCompleted: true, ReleaseDate: releasedAt,
			EpisodeRuntime: 45, BackdropUrl: "https://cdn/d/b.jpg",
		}), "drama", cardmeta.Meta{ReleaseDate: releasedAt, Rating: 8.1, TotalEpisodes: 30, IsCompleted: boolRef(true)}},
		{"movie (片长分钟换算成秒)", movieToInfo(&moviev1.Movie{
			Id: 3, TitleCn: "x", Rating: 8.6, Runtime: 169, ReleaseDate: releasedAt,
		}), "movie", cardmeta.Meta{ReleaseDate: releasedAt, Rating: 8.6, DurationSeconds: 169 * 60}},
		{"av", avToInfo(&avv1.AV{
			Id: 4, Code: "ABC-123", Duration: 120, ReleaseDate: releasedAt,
		}), "av", cardmeta.Meta{ReleaseDate: releasedAt, DurationSeconds: 120 * 60}},
		{"ura_anime (不给总集数)", uraAnimeToInfo(&uraanimev1.UraAnime{
			Id: 5, TitleJp: "x", Duration: 25, ReleaseDate: releasedAt,
		}), "ura_anime", cardmeta.Meta{ReleaseDate: releasedAt, DurationSeconds: 25 * 60}},
		{"threed (卷号不是集数)", threedToInfo(&threedv1.Threed{
			Id: 6, Title: "x", TotalEpisodes: 4, Volume: 2, ReleaseDate: releasedAt,
		}), "threed", cardmeta.Meta{ReleaseDate: releasedAt, TotalEpisodes: 4}},
		{"clip", clipToInfo(&clipv1.Clip{
			Id: 7, Title: "x", TotalEpisodes: 12, ReleaseDate: releasedAt,
		}), "clip", cardmeta.Meta{ReleaseDate: releasedAt, TotalEpisodes: 12}},
		// 什么都没有: 全是零值, IsCompleted 仍带 (anime 恒给这项)。
		{"anime 空对象", animeToInfo(&animev1.Anime{Id: 8}), "anime", cardmeta.Meta{IsCompleted: boolRef(false)}},
		{"movie 空对象", movieToInfo(&moviev1.Movie{Id: 9}), "movie", cardmeta.Meta{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.info.MediaType != c.wantType {
				t.Fatalf("mediaType: 期望 %q, 实际 %q", c.wantType, c.info.MediaType)
			}
			if !sameMeta(c.info.Meta, c.want) {
				t.Fatalf("副标题字段不对:\n 期望 %+v\n 实际 %+v", c.want, c.info.Meta)
			}
		})
	}
}

// ⭐ 音声: 没有封面 (coverUrl 空串, 客户端画徽记), 卡片字段整份取 cardmeta.Voice —— 与浏览卡片同一出处。
func Test补全_音声(t *testing.T) {
	v := &voicev1.Voice{Id: 604, Title: "第一夜", Author: "小烟、小琳", DurationSec: 1834, Series: "夜话",
		EpisodeNo: 2, Studio: "步非烟", Season: 3, VoiceType: "audio_drama", Description: "简介"}
	got := voiceToInfo(v)
	if got.ID != 604 || got.Title != "第一夜" || got.MediaType != "voice" || got.CoverURL != "" || got.BackdropURL != "" {
		t.Fatalf("音声的基本字段不对: %+v", got)
	}
	want := cardmeta.Voice(v)
	if !reflect.DeepEqual(got.Meta, want) {
		t.Fatalf("音声的卡片字段应整份取 cardmeta.Voice:\n 期望 %+v\n 实际 %+v", want, got.Meta)
	}
	if voiceToInfo(nil) != nil {
		t.Fatal("nil 输入应得 nil")
	}
}
