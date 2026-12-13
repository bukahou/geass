package detail

import (
	"testing"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ AV: 行的顺序、主演多值且可点 (actress)、厂牌 / 品牌 / 系列可点、导演不可点 (by-facet 不支持)、片长按分钟。
// 演职员: 主演的身份是 actor, 跳转维度是 actress (av 的人名维度)。
func Test资料_AV(t *testing.T) {
	a := &avv1.AV{
		Code: "SSIS-936", Title: "片名", Actress: "鷲尾めい, 凪ひかる", Maker: "S1", Label: "S1 NO.1 STYLE",
		Series: "系列", Director: "導演", ReleaseDate: tsJST(2023, 11, 7), Duration: 120,
	}
	p := avProfile(a)
	assertRows(t, p.info, []rowView{
		{key: api.DetailInfoKeyCode, kind: api.DetailInfoKindText, value: "SSIS-936"},
		{key: api.DetailInfoKeyActress, kind: api.DetailInfoKindText, value: "鷲尾めい", values: 2, facet: api.FacetFieldActress},
		{key: api.DetailInfoKeyMaker, kind: api.DetailInfoKindText, value: "S1", facet: api.FacetFieldMaker},
		{key: api.DetailInfoKeyLabel, kind: api.DetailInfoKindText, value: "S1 NO.1 STYLE", facet: api.FacetFieldLabel},
		{key: api.DetailInfoKeySeries, kind: api.DetailInfoKindText, value: "系列", facet: api.FacetFieldSeries},
		{key: api.DetailInfoKeyDirector, kind: api.DetailInfoKindText, value: "導演"},
		{key: api.DetailInfoKeyReleased, kind: api.DetailInfoKindDate, value: "2023-11-07"},
		{key: api.DetailInfoKeyRuntime, kind: api.DetailInfoKindMinutes, value: "120"},
	})
	if len(p.credits) != 2 || p.credits[1].Name != "凪ひかる" || p.credits[1].Roles[0] != api.CreditRoleActor ||
		p.credits[1].FacetField == nil || *p.credits[1].FacetField != api.FacetFieldActress {
		t.Fatalf("主演应可点去 actress, 实际 %+v", p.credits)
	}
	if p.altTitles != nil {
		t.Fatalf("AV 不给别名, 实际 %v", p.altTitles)
	}
}

// 里番: 制作 / 品牌 / 系列可点, 卷号是整数行, 没有演职员; 3D: 工作室 / 系列可点; 短剧: 不给出演 (资料行与演职员都没有)、不给发行日。
func Test资料_里番_3D_短剧(t *testing.T) {
	u := uraAnimeProfile(&uraanimev1.UraAnime{Maker: "M", Label: "L", Series: "S", Volume: 2, Duration: 25, Resolution: "1080p"})
	assertRows(t, u.info, []rowView{
		{key: api.DetailInfoKeyMaker, kind: api.DetailInfoKindText, value: "M", facet: api.FacetFieldMaker},
		{key: api.DetailInfoKeyLabel, kind: api.DetailInfoKindText, value: "L", facet: api.FacetFieldLabel},
		{key: api.DetailInfoKeySeries, kind: api.DetailInfoKindText, value: "S", facet: api.FacetFieldSeries},
		{key: api.DetailInfoKeyVolume, kind: api.DetailInfoKindCount, value: "2"},
		{key: api.DetailInfoKeyRuntime, kind: api.DetailInfoKindMinutes, value: "25"},
		{key: api.DetailInfoKeyResolution, kind: api.DetailInfoKindText, value: "1080p"},
	})
	if u.credits != nil {
		t.Fatalf("里番没有演职员, 实际 %+v", u.credits)
	}
	th := threedProfile(&threedv1.Threed{Studio: "St", Series: "Se", TotalEpisodes: 3})
	assertRows(t, th.info, []rowView{
		{key: api.DetailInfoKeyStudio, kind: api.DetailInfoKindText, value: "St", facet: api.FacetFieldStudio},
		{key: api.DetailInfoKeySeries, kind: api.DetailInfoKindText, value: "Se", facet: api.FacetFieldSeries},
		{key: api.DetailInfoKeyEpisodes, kind: api.DetailInfoKindCount, value: "3"},
	})
	// 阳性对照: 装置里有出演 (甲) —— 不出是规则, 不是没有数据
	c := clipProfile(&clipv1.Clip{Actors: "甲", TotalEpisodes: 2, ReleaseDate: tsJST(2024, 1, 1)})
	assertRows(t, c.info, []rowView{
		{key: api.DetailInfoKeyEpisodes, kind: api.DetailInfoKindCount, value: "2"},
	})
	if c.credits != nil {
		t.Fatalf("短剧不给演职员 (出演), 实际 %+v", c.credits)
	}
}

// ⭐ 集数行: 两集以上才出, 所有类型同一规则 (1 集、0 / 不知道都不出)。
func Test资料_只有一集不出集数(t *testing.T) {
	hasEpisodes := func(rows []api.DetailInfoRow) bool {
		for _, r := range rows {
			if r.Key == api.DetailInfoKeyEpisodes {
				return true
			}
		}
		return false
	}
	for n, want := range map[int32]bool{0: false, 1: false, 2: true, 12: true} {
		for name, rows := range map[string][]api.DetailInfoRow{
			"anime":  animeProfile(&animev1.Anime{TotalEpisodes: n}, "").info,
			"drama":  dramaProfile(&dramav1.Drama{TotalEpisodes: n}, "").info,
			"threed": threedProfile(&threedv1.Threed{TotalEpisodes: n}).info,
			"clip":   clipProfile(&clipv1.Clip{TotalEpisodes: n}).info,
		} {
			if got := hasEpisodes(rows); got != want {
				t.Errorf("%s 共 %d 集: 集数行应 %v, 实际 %v (%+v)", name, n, want, got, rows)
			}
		}
	}
}
