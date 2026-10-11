package music

import (
	"strings"
	"testing"
	"time"
)

// ⭐ 这条钉的是一个【实测踩过的静默失败】: 列表查询把歌词也发了出去。
//
// 根因是 GORM 里【显式 Select 优先于 Omit】—— 本包为了 JOIN 出歌手名必须写 Select,
// 于是 Omit("lyrics") 被静默忽略, 312 首里 310 首带着歌词过网关, 没有任何报错。
// ⇒ 列表用的列清单里【不能】出现 lyrics 本身 (lyrics_format 是小字段, 要留)。
func Test列表列清单_不含歌词(t *testing.T) {
	cols := strings.Split(songListColumns, ",")
	for _, c := range cols {
		if strings.TrimSpace(c) == "music_song.lyrics" {
			t.Fatal("列表列清单里出现了 lyrics —— 一页 20 首会多发几十 KB, 而列表不显示它")
		}
	}
	if !strings.Contains(songListColumns, "music_song.lyrics_format") {
		t.Fatal("lyrics_format 应保留 —— 客户端靠它判断能不能做滚动歌词")
	}
	// 阳性对照: 清单本身要是真的取了列, 而不是空字符串让断言恒过。
	if !strings.Contains(songListColumns, "music_song.title") {
		t.Fatal("列清单看起来是空的, 这条测试就失去了判别力")
	}
}

func Test署名解析_坏JSON不影响整条记录(t *testing.T) {
	got := creditsFromJSON(`[{"artist_id":1,"name":"许嵩","join":" & "},{"artist_id":9,"name":"黄龄","join":""}]`)
	if len(got) != 2 || got[0].GetName() != "许嵩" || got[0].GetJoin() != " & " || got[1].GetArtistId() != 9 {
		t.Fatalf("署名解析错: %+v", got)
	}
	// ⚠️ 署名只影响"名字能不能点", ⛔ 不该让专辑整个打不开。
	if creditsFromJSON("{坏的") != nil || creditsFromJSON("") != nil {
		t.Fatal("坏 JSON / 空串应返回 nil 而不是 panic")
	}
}

// 发行日期原样给 'YYYY-MM-DD'; ⚠️ 按精度截断是网关的事 (用户 2026-09-16 裁定), 这里不截。
func Test专辑映射_日期与空封面(t *testing.T) {
	d := time.Date(2008, 5, 1, 0, 0, 0, 0, time.UTC)
	p := albumToProto(&AlbumView{MusicAlbum: &MusicAlbum{
		ID: 1, Title: "寻雾启示", ReleaseDate: &d, DatePrecision: "month", AlbumType: "album",
	}})
	if p.GetReleaseDate() != "2008-05-01" || p.GetDatePrecision() != "month" {
		t.Fatalf("日期应原样带精度交给网关, 实际 %q/%q", p.GetReleaseDate(), p.GetDatePrecision())
	}
	// ⭐ 空封面 = 空串 (24 张单曲如此), 客户端据此画占位徽记。
	if p.GetCoverUrl() != "" {
		t.Fatalf("没有封面时应为空串, 实际 %q", p.GetCoverUrl())
	}
	// 未知发行日 → 空串, ⛔ 不发 0001-01-01。
	if q := albumToProto(&AlbumView{MusicAlbum: &MusicAlbum{ID: 2, Title: "x"}}); q.GetReleaseDate() != "" {
		t.Fatalf("发行日未知时应为空串, 实际 %q", q.GetReleaseDate())
	}
}

// ⭐ 一首歌可以挂多张专辑 (许嵩《半城烟沙》): 出处要全给, 封面取第一张。
func Test歌曲映射_多出处与封面(t *testing.T) {
	s := songToProto(&SongView{
		MusicSong: &MusicSong{ID: 7, Title: "半城烟沙", ArtistDisplay: "许嵩", Duration: 245},
		URL:       "https://cdn.invalid/Music/x.mp3",
		CoverURL:  "https://cdn.invalid/Music/cover.jpg",
		Albums: []AlbumRefRow{
			{AlbumID: 11, Title: "半城烟沙", Position: 1},
			{AlbumID: 12, Title: "苏格拉没有底", Position: 3},
		},
	})
	if len(s.GetAlbums()) != 2 || s.GetAlbums()[1].GetPosition() != 3 {
		t.Fatalf("出处应全给 (客户端才知道它被收在几处), 实际 %+v", s.GetAlbums())
	}
	if s.GetUrl() == "" || s.GetCoverUrl() == "" {
		t.Fatal("播放地址与封面应透传")
	}
}
