package shared

import (
	"testing"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ albumType 必须来自下游那一列, ⛔ 不能用曲目数推断 ——
// single 的曲目数全是 1, 但库里另有 19 张【真专辑】也只收了 1 首。
// 这条用"曲目数=1 的 album"当输入, 正是那 19 张的形状。
func Test专辑卡片_类型来自下游而不是曲目数(t *testing.T) {
	c := CardFromMusicAlbum(&musicv1.Album{
		Id: 847, Title: "半城烟沙", ArtistDisplay: "许嵩", AlbumType: "album",
		TrackCount: 1, ReleaseDate: "2011-01-05", CoverUrl: "https://cdn.invalid/a.jpg",
	})
	if c.AlbumType == nil || *c.AlbumType != api.MediaCardAlbumType("album") {
		t.Fatalf("只收 1 首的真专辑不该被当成单曲, 实际 %v", c.AlbumType)
	}
	if c.Year == nil || *c.Year != 2011 {
		t.Fatalf("年份应从发行日字符串取, 实际 %v", c.Year)
	}
	if c.Artist == nil || *c.Artist != "许嵩" {
		t.Fatalf("artist 应给署名, 实际 %v", c.Artist)
	}
}

// 没有封面的 24 张单曲: coverUrl 空串 = 这张没有封面, 客户端画占位徽记。
// ⛔ 不是数据缺失, 也⛔不造占位图 URL —— 与 voice 同一约定。
func Test专辑卡片_无封面为空串且年份可缺(t *testing.T) {
	c := CardFromMusicAlbum(&musicv1.Album{Id: 854, Title: "半城烟沙", AlbumType: "single"})
	if c.CoverUrl != "" {
		t.Fatalf("无封面应为空串, 实际 %q", c.CoverUrl)
	}
	if c.Year != nil {
		t.Fatalf("无发行日时年份应省略, 实际 %v", c.Year)
	}
}

// ⭐ 歌曲卡片带播放地址与出处 —— 「随机 N 首」一次请求就能成播放队列。
// ⭐ 出处可能多张 (同一首收在单曲与专辑里), 要全给。
func Test歌曲卡片_带播放地址与多出处(t *testing.T) {
	c := CardFromMusicSong(&musicv1.Song{
		Id: 2229, Title: "半城烟沙", ArtistDisplay: "许嵩", Duration: 245,
		Url: "https://cdn.invalid/x.mp3", CoverUrl: "https://cdn.invalid/c.jpg",
		Albums: []*musicv1.AlbumRef{
			{AlbumId: 847, Title: "半城烟沙", Position: 1},
			{AlbumId: 854, Title: "半城烟沙", Position: 1},
		},
	})
	if c.MediaType != api.MediaTypeSong {
		t.Fatalf("歌曲卡片的类型应是 song, 实际 %s", c.MediaType)
	}
	if c.StreamUrl == nil || *c.StreamUrl == "" {
		t.Fatal("列表就要给播放地址, 否则客户端得为每首歌再打一次详情")
	}
	if c.Albums == nil || len(*c.Albums) != 2 || (*c.Albums)[1].MediaId != 854 {
		t.Fatalf("出处应全给 (两个不同的专辑 id), 实际 %v", c.Albums)
	}
	if c.DurationSeconds == nil || *c.DurationSeconds != 245 {
		t.Fatalf("时长应透传, 实际 %v", c.DurationSeconds)
	}
}

// ⭐ 只知到年 / 月的发行日, 库里补的是 01-01 / 01 ——
// 原样发出去客户端会印成「2006 年 1 月 1 日」, 那是【说了一件假的事】。
func Test发行日截断_按精度(t *testing.T) {
	cases := []struct{ date, precision, want string }{
		{"2006-06-01", "month", "2006-06"},
		{"2008-01-01", "year", "2008"},
		{"2011-01-05", "day", "2011-01-05"},
		// 精度认不出来时原样给, ⛔ 不猜。
		{"2011-01-05", "", "2011-01-05"},
	}
	for _, c := range cases {
		got := DateByPrecision(c.date, c.precision)
		if got == nil || *got != c.want {
			t.Errorf("%s/%s 应得 %s, 实际 %v", c.date, c.precision, c.want, got)
		}
	}
	if DateByPrecision("", "day") != nil {
		t.Error("无发行日应返回 nil, ⛔ 不发空串")
	}
}
