package detail

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	"github.com/bukahou/geass/gen/media/music/v1/musicv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// 只覆盖用到的两个方法, 其余靠嵌入接口 —— 与本文件其它 fake 同一手法。
type fakeMusicClient struct {
	musicv1connect.MusicServiceClient
	album *musicv1.GetAlbumResponse
	song  *musicv1.Song
}

func (f fakeMusicClient) GetAlbum(context.Context, *connect.Request[musicv1.GetAlbumRequest]) (*connect.Response[musicv1.GetAlbumResponse], error) {
	return connect.NewResponse(f.album), nil
}

func (f fakeMusicClient) GetSong(context.Context, *connect.Request[musicv1.GetSongRequest]) (*connect.Response[musicv1.GetSongResponse], error) {
	return connect.NewResponse(&musicv1.GetSongResponse{Song: f.song}), nil
}

// ⭐ 专辑详情: 走【新表】、发行日按精度截断、曲目用关联表的曲序、跳转用主歌手本名。
func Test详情接线_专辑走新表(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Music: fakeMusicClient{album: &musicv1.GetAlbumResponse{
		Album: &musicv1.Album{
			Id: 12, Title: "寻雾启示", ArtistDisplay: "许嵩 & 黄龄", PrimaryArtistName: "许嵩",
			AlbumType: "album", Category: "流行", Description: "简介",
			// ⚠️ 只知到月 —— 库里补的是 01 日。
			ReleaseDate: "2008-05-01", DatePrecision: "month", TrackCount: 11,
		},
		Songs: []*musicv1.Song{
			{Id: 1, Title: "有何不可", Url: "https://cdn.invalid/1.mp3", Duration: 240, Lyrics: "[00:01]词",
				Albums: []*musicv1.AlbumRef{{AlbumId: 12, Position: 3}}},
			{Id: 2, Title: "没有播放地址的", Duration: 100},
		},
		TotalDuration: i32(340),
	}}}}

	c, err := h.fetchCore(context.Background(), api.MediaTypeAlbum, 12)
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if c.releaseDate == nil || *c.releaseDate != "2008-05" {
		t.Errorf("只知到月时应给 2008-05, 实际 %v —— 给 2008-05-01 就是说了一件假的事", c.releaseDate)
	}
	if c.totalDuration == nil || *c.totalDuration != 340 {
		t.Errorf("总时长照 music 服务给的 (340), 实际 %v", c.totalDuration)
	}
	if len(c.episodes) != 1 {
		t.Fatalf("没有播放地址的曲目应跳过, 实际 %d 条", len(c.episodes))
	}
	if c.episodes[0].Num != 3 {
		t.Errorf("曲序应取关联表的 position(3), ⛔ 不是数组下标(1), 实际 %d", c.episodes[0].Num)
	}
	if c.episodes[0].Lyrics == nil || c.episodes[0].DurationSeconds == nil {
		t.Error("曲目应带歌词与时长")
	}
	// ⭐ 跳转用主歌手本名: 拿 artist_display「许嵩 & 黄龄」去 by-facet 一张都查不到。
	var artist string
	for _, f := range c.facets {
		if f.Field == api.FacetFieldArtist {
			artist = f.Value
		}
	}
	if artist != "许嵩" {
		t.Errorf("歌手 facet 应是主歌手本名, 实际 %q", artist)
	}
	if c.card.AlbumType == nil || string(*c.card.AlbumType) != "album" {
		t.Errorf("卡片应带专辑类型, 实际 %v", c.card.AlbumType)
	}
}

// ⭐ 歌曲详情: 自己就是唯一一条"分集"; 无简介、无分类。
func Test详情接线_歌曲(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Music: fakeMusicClient{song: &musicv1.Song{
		Id: 2229, Title: "半城烟沙", ArtistDisplay: "许嵩", PrimaryArtistName: "许嵩",
		Duration: 245, Url: "https://cdn.invalid/x.mp3", Lyrics: "[00:01]词", LyricsFormat: "lrc",
		Albums: []*musicv1.AlbumRef{{AlbumId: 847, Title: "半城烟沙", Position: 1}},
	}}}}

	c, err := h.fetchCore(context.Background(), api.MediaTypeSong, 2229)
	if err != nil {
		t.Fatalf("取详情失败: %v", err)
	}
	if len(c.episodes) != 1 || c.episodes[0].Url == "" {
		t.Fatalf("歌曲应有且只有一条带地址的分集, 实际 %+v", c.episodes)
	}
	if c.desc != "" {
		t.Errorf("歌曲不设简介 (用户裁定), 实际 %q", c.desc)
	}
	if len(c.facets) != 1 || c.facets[0].Field != api.FacetFieldArtist {
		t.Errorf("歌曲只有歌手一个维度 (分类挂在专辑上), 实际 %+v", c.facets)
	}
	if c.card.MediaType != api.MediaTypeSong {
		t.Errorf("卡片类型应是 song, 实际 %s", c.card.MediaType)
	}
}
