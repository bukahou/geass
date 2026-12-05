package music

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
)

// mapper.go: GORM model → proto message。

// creditsFromJSON 解析 artist_credit 这一列。
//
// ⚠️ 解析失败【不让整条记录失败】: 署名的结构化形式只影响"名字能不能点",
// 而 artist_display 已经能显示。⛔ 为一个装饰性字段让专辑打不开是不划算的。
func creditsFromJSON(raw string) []*musicv1.ArtistCredit {
	if raw == "" {
		return nil
	}
	var rows []struct {
		ArtistID int64  `json:"artist_id"`
		Name     string `json:"name"`
		Join     string `json:"join"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		slog.Warn("署名 JSON 解析失败, 已跳过结构化署名", "error", err)
		return nil
	}
	out := make([]*musicv1.ArtistCredit, 0, len(rows))
	for _, r := range rows {
		out = append(out, &musicv1.ArtistCredit{ArtistId: r.ArtistID, Name: r.Name, Join: r.Join})
	}
	return out
}

func albumToProto(v *AlbumView) *musicv1.Album {
	if v == nil || v.MusicAlbum == nil {
		return nil
	}
	a := v.MusicAlbum
	out := &musicv1.Album{
		Id:                a.ID,
		Title:             a.Title,
		ArtistDisplay:     a.ArtistDisplay,
		Credits:           creditsFromJSON(a.ArtistCredit),
		PrimaryArtistId:   a.PrimaryArtistID,
		PrimaryArtistName: a.PrimaryArtistName,
		AlbumType:         a.AlbumType,
		Category:          a.Category,
		DatePrecision:     a.DatePrecision,
		CoverUrl:          v.CoverURL,
		Description:       a.Description,
		TrackCount:        a.TrackCount,
	}
	if a.ReleaseDate != nil {
		// ⚠️ 原样给 'YYYY-MM-DD'; 按精度截断是网关的事 (用户 2026-09-16 裁定)。
		out.ReleaseDate = a.ReleaseDate.Format("2006-01-02")
	}
	return out
}

func albumsToProto(items []*AlbumView) []*musicv1.Album {
	out := make([]*musicv1.Album, 0, len(items))
	for _, a := range items {
		if p := albumToProto(a); p != nil {
			out = append(out, p)
		}
	}
	return out
}

func songToProto(v *SongView) *musicv1.Song {
	if v == nil || v.MusicSong == nil {
		return nil
	}
	s := v.MusicSong
	refs := make([]*musicv1.AlbumRef, 0, len(v.Albums))
	for _, r := range v.Albums {
		refs = append(refs, &musicv1.AlbumRef{AlbumId: r.AlbumID, Title: r.Title, Position: r.Position})
	}
	return &musicv1.Song{
		Id:                s.ID,
		Title:             s.Title,
		ArtistDisplay:     s.ArtistDisplay,
		Credits:           creditsFromJSON(s.ArtistCredit),
		PrimaryArtistId:   s.PrimaryArtistID,
		PrimaryArtistName: s.PrimaryArtistName,
		Duration:          s.Duration,
		Url:               v.URL,
		AudioStatus:       s.AudioStatus,
		Lyrics:            s.Lyrics,
		LyricsFormat:      s.LyricsFormat,
		Albums:            refs,
		CoverUrl:          v.CoverURL,
		ReleaseDate:       releaseDateString(v.ReleaseDate),
		DatePrecision:     v.DatePrecision,
	}
}

// releaseDateString 原样给 'YYYY-MM-DD'; nil 给空串。按精度截断是网关的事 (用户 2026-09-16 裁定)。
func releaseDateString(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format("2006-01-02")
}

func songsToProto(items []*SongView) []*musicv1.Song {
	out := make([]*musicv1.Song, 0, len(items))
	for _, s := range items {
		if p := songToProto(s); p != nil {
			out = append(out, p)
		}
	}
	return out
}

func albumPageToProto(p *AlbumPage) *musicv1.AlbumPage {
	if p == nil {
		return nil
	}
	return &musicv1.AlbumPage{
		Items: albumsToProto(p.Items), Total: p.Total,
		Page: int32(p.Page), PageSize: int32(p.PageSize),
	}
}

func songPageToProto(p *SongPage) *musicv1.SongPage {
	if p == nil {
		return nil
	}
	return &musicv1.SongPage{
		Items: songsToProto(p.Items), Total: p.Total,
		Page: int32(p.Page), PageSize: int32(p.PageSize),
	}
}

// albumGroupFromProto 把 proto 的分组枚举翻成仓储的 AlbumGroup。
//
// ⚠️ 认不出的值 (更新的调用方发来的新分组) 报错而不是当成「不分组」:
// 当成不分组会把全部专辑当作那一组返回, 调用方看不出筛选没生效。
func albumGroupFromProto(g musicv1.AlbumGroup) (AlbumGroup, error) {
	switch g {
	case musicv1.AlbumGroup_ALBUM_GROUP_UNSPECIFIED:
		return AlbumGroupAll, nil
	case musicv1.AlbumGroup_ALBUM_GROUP_ALBUMS:
		return AlbumGroupAlbums, nil
	case musicv1.AlbumGroup_ALBUM_GROUP_SINGLES:
		return AlbumGroupSingles, nil
	}
	return AlbumGroupAll, fmt.Errorf("不认识的专辑分组: %d", int32(g))
}
