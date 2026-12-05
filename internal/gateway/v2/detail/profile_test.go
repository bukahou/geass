package detail

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	"github.com/bukahou/geass/gen/media/anime/v1/animev1connect"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	"github.com/bukahou/geass/gen/media/drama/v1/dramav1connect"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

var jst = time.FixedZone("JST", 9*3600)

func tsJST(y int, m time.Month, d int) *timestamppb.Timestamp {
	return timestamppb.New(time.Date(y, m, d, 0, 0, 0, 0, jst))
}

// rowView 是断言用的扁平形状: 指针字段拆成值, 一行一个可比较的结构。
type rowView struct {
	key    api.DetailInfoKey
	kind   api.DetailInfoKind
	value  string
	values int // values 的个数, 0 = 不带
	facet  api.FacetField
	href   string
}

func viewRows(rows []api.DetailInfoRow) []rowView {
	out := make([]rowView, 0, len(rows))
	for _, r := range rows {
		v := rowView{key: r.Key, kind: r.Kind, value: r.Value}
		if r.Values != nil {
			v.values = len(*r.Values)
		}
		if r.FacetField != nil {
			v.facet = *r.FacetField
		}
		if r.Href != nil {
			v.href = *r.Href
		}
		out = append(out, v)
	}
	return out
}

func assertRows(t *testing.T, got []api.DetailInfoRow, want []rowView) {
	t.Helper()
	g := viewRows(got)
	if len(g) != len(want) {
		t.Fatalf("应有 %d 行, 实际 %d 行:\n%+v", len(want), len(g), g)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Fatalf("第 %d 行应是 %+v, 实际 %+v\n全部: %+v", i, want[i], g[i], g)
		}
	}
}

// ⭐ 电影: 行的顺序、多值 (value 第一个 + values 全部)、facetField 的有无 (导演 / 国家可点, 编剧不可点)、
// 语言码 cn → yue、IMDb 的 href、与标题相同的原名不出、没有值的行不出 (分辨率空)。
func Test资料_电影(t *testing.T) {
	m := &moviev1.Movie{
		TitleCn: "无间道", TitleOriginal: "無間道", ReleaseDate: tsJST(2002, 12, 12), Runtime: 101,
		Director: "刘伟强,麦兆辉", Writers: "麦兆辉,庄文强", Actors: "刘德华,梁朝伟,麦兆辉",
		Country: "HK", Language: "cn", Rating: 8.2, ImdbId: "tt0338564", Tagline: "出来混, 迟早要还的",
	}
	p := movieProfile(m, "无间道")
	assertRows(t, p.info, []rowView{
		{key: api.DetailInfoKeyTitleOriginal, kind: api.DetailInfoKindText, value: "無間道"},
		{key: api.DetailInfoKeyReleased, kind: api.DetailInfoKindDate, value: "2002-12-12"},
		{key: api.DetailInfoKeyRuntime, kind: api.DetailInfoKindMinutes, value: "101"},
		{key: api.DetailInfoKeyDirector, kind: api.DetailInfoKindText, value: "刘伟强", values: 2, facet: api.FacetFieldDirector},
		{key: api.DetailInfoKeyWriter, kind: api.DetailInfoKindText, value: "麦兆辉", values: 2},
		{key: api.DetailInfoKeyCountry, kind: api.DetailInfoKindRegion, value: "HK", facet: api.FacetFieldCountry},
		{key: api.DetailInfoKeyLanguage, kind: api.DetailInfoKindLanguage, value: "yue"},
		{key: api.DetailInfoKeyRating, kind: api.DetailInfoKindRating, value: "8.2"},
		{key: api.DetailInfoKeyImdb, kind: api.DetailInfoKindLink, value: "tt0338564", href: "https://www.imdb.com/title/tt0338564/"},
	})
	if p.tagline != "出来混, 迟早要还的" || len(p.altTitles) != 1 || p.altTitles[0] != "無間道" {
		t.Fatalf("宣传语 / 别名不对: %q %v", p.tagline, p.altTitles)
	}
	// 演职员: 导演 → 编剧 → 主演; 麦兆辉三职合一条, 排在他第一次出现 (导演) 的位置; 可点维度取第一个支持的 (导演)。
	want := []struct {
		name  string
		roles []api.CreditRole
		facet api.FacetField
	}{
		{"刘伟强", []api.CreditRole{api.CreditRoleDirector}, api.FacetFieldDirector},
		{"麦兆辉", []api.CreditRole{api.CreditRoleDirector, api.CreditRoleWriter, api.CreditRoleActor}, api.FacetFieldDirector},
		{"庄文强", []api.CreditRole{api.CreditRoleWriter}, ""}, // 只是编剧: 不可点
		{"刘德华", []api.CreditRole{api.CreditRoleActor}, api.FacetFieldActor},
		{"梁朝伟", []api.CreditRole{api.CreditRoleActor}, api.FacetFieldActor},
	}
	if len(p.credits) != len(want) {
		t.Fatalf("应有 %d 人, 实际 %+v", len(want), p.credits)
	}
	for i, w := range want {
		c := p.credits[i]
		facet := api.FacetField("")
		if c.FacetField != nil {
			facet = *c.FacetField
		}
		if c.Name != w.name || len(c.Roles) != len(w.roles) || facet != w.facet {
			t.Fatalf("第 %d 人应是 %+v, 实际 %+v (facet %q)", i, w, c, facet)
		}
		for j := range w.roles {
			if c.Roles[j] != w.roles[j] {
				t.Fatalf("%s 的身份顺序应是 %v, 实际 %v", w.name, w.roles, c.Roles)
			}
		}
	}
}

// 原名与中文名相同 → 原名行与别名都不出; 编号不像 IMDb 的 → 不出 IMDb 行; 其余语言原样。
func Test资料_电影_重复原名与坏IMDb编号(t *testing.T) {
	p := movieProfile(&moviev1.Movie{TitleCn: "Interstellar", TitleOriginal: "Interstellar", Language: "en", ImdbId: "../x"}, "Interstellar")
	assertRows(t, p.info, []rowView{{key: api.DetailInfoKeyLanguage, kind: api.DetailInfoKindLanguage, value: "en"}})
	if p.altTitles != nil {
		t.Fatalf("与标题相同的原名不该进别名, 实际 %v", p.altTitles)
	}
}

// ⭐ 动画: 日文 / 英文名、形式、季度 (2023夏 → 2023-summer)、首播、集数、工作室 (可点)、
// 导演 (⛔ 不可点: by-facet 不支持 anime + director)、评分。演职员: 工作室 → 导演。
func Test资料_动画(t *testing.T) {
	a := &animev1.Anime{
		TitleCn: "葬送的芙莉莲", TitleJp: "葬送のフリーレン", TitleEn: "Frieren", AnimeType: "TV",
		Season: "2023秋", ReleaseDate: tsJST(2023, 9, 29), TotalEpisodes: 28,
		Studio: "MADHOUSE", Director: "斋藤圭一郎", Rating: 9,
	}
	p := animeProfile(a, "葬送的芙莉莲")
	assertRows(t, p.info, []rowView{
		{key: api.DetailInfoKeyTitleJp, kind: api.DetailInfoKindText, value: "葬送のフリーレン"},
		{key: api.DetailInfoKeyTitleEn, kind: api.DetailInfoKindText, value: "Frieren"},
		{key: api.DetailInfoKeyFormat, kind: api.DetailInfoKindText, value: "TV"},
		{key: api.DetailInfoKeyAnimeSeason, kind: api.DetailInfoKindSeason, value: "2023-autumn"},
		{key: api.DetailInfoKeyPremiered, kind: api.DetailInfoKindDate, value: "2023-09-29"},
		{key: api.DetailInfoKeyEpisodes, kind: api.DetailInfoKindCount, value: "28"},
		{key: api.DetailInfoKeyStudio, kind: api.DetailInfoKindText, value: "MADHOUSE", facet: api.FacetFieldStudio},
		{key: api.DetailInfoKeyDirector, kind: api.DetailInfoKindText, value: "斋藤圭一郎"},
		{key: api.DetailInfoKeyRating, kind: api.DetailInfoKindRating, value: "9.0"},
	})
	if len(p.altTitles) != 2 || p.altTitles[0] != "葬送のフリーレン" || p.altTitles[1] != "Frieren" {
		t.Fatalf("别名应是 [日文, 英文], 实际 %v", p.altTitles)
	}
	if len(p.credits) != 2 || p.credits[0].FacetField == nil || *p.credits[0].FacetField != api.FacetFieldStudio || p.credits[1].FacetField != nil {
		t.Fatalf("工作室可点、导演不可点, 实际 %+v", p.credits)
	}
	// 季度认不出 → 不出这一行; 没有中文名时标题就是日文名 → 日文名行与别名都不出。
	p = animeProfile(&animev1.Anime{TitleJp: "x", Season: "未知"}, "x")
	if len(p.info) != 0 || p.altTitles != nil {
		t.Fatalf("应没有任何行与别名, 实际 %+v %v", p.info, p.altTitles)
	}
}

// ⭐ 剧集: 原名 (与标题同则不出)、形式、第几季 (>0)、首播 / 完结、集数、单集时长、导演 (多值, 不可点)、
// 国家 (可点)、评分。演职员: 导演 → 主演, 剧集的都不可点。
func Test资料_剧集(t *testing.T) {
	d := &dramav1.Drama{
		TitleCn: "繁花", TitleOriginal: "繁花", DramaType: "TV", SeasonNumber: 1,
		ReleaseDate: tsJST(2023, 12, 27), EndDate: tsJST(2024, 1, 9), TotalEpisodes: 30, EpisodeRuntime: 45,
		Director: "王家卫, 许宏宇", Actors: "胡歌, 马伊琍", Country: "CN", Rating: 8.1,
	}
	p := dramaProfile(d, "繁花")
	assertRows(t, p.info, []rowView{
		{key: api.DetailInfoKeyFormat, kind: api.DetailInfoKindText, value: "TV"},
		{key: api.DetailInfoKeySeasonNumber, kind: api.DetailInfoKindCount, value: "1"},
		{key: api.DetailInfoKeyPremiered, kind: api.DetailInfoKindDate, value: "2023-12-27"},
		{key: api.DetailInfoKeyEnded, kind: api.DetailInfoKindDate, value: "2024-01-09"},
		{key: api.DetailInfoKeyEpisodes, kind: api.DetailInfoKindCount, value: "30"},
		{key: api.DetailInfoKeyEpisodeRuntime, kind: api.DetailInfoKindMinutes, value: "45"},
		{key: api.DetailInfoKeyDirector, kind: api.DetailInfoKindText, value: "王家卫", values: 2},
		{key: api.DetailInfoKeyCountry, kind: api.DetailInfoKindRegion, value: "CN", facet: api.FacetFieldCountry},
		{key: api.DetailInfoKeyRating, kind: api.DetailInfoKindRating, value: "8.1"},
	})
	if len(p.credits) != 4 {
		t.Fatalf("应有 2 导演 + 2 主演, 实际 %+v", p.credits)
	}
	for _, c := range p.credits {
		if c.FacetField != nil {
			t.Fatalf("剧集的导演 / 主演 by-facet 不支持, 不该可点: %+v", c)
		}
	}
}

// ===== 接线: GetMediaDetail 把资料块与过滤后的 facets 发出去 =====

type profileFakeAnime struct {
	animev1connect.AnimeServiceClient
	a *animev1.Anime
}

func (f profileFakeAnime) GetByID(context.Context, *connect.Request[animev1.GetByIDRequest]) (*connect.Response[animev1.GetByIDResponse], error) {
	return connect.NewResponse(&animev1.GetByIDResponse{Detail: &animev1.AnimeDetail{Anime: f.a}}), nil
}

// ⭐ 动画的「导演」chip 不再发 (by-facet 不支持 anime + director, 点了是 400); 工作室照发。
// 资料块进了响应, 空的项省略 (动画没有宣传语)。
func Test详情接线_资料块与可点chip(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Anime: profileFakeAnime{a: &animev1.Anime{
		Id: 1, TitleCn: "葬送的芙莉莲", TitleJp: "葬送のフリーレン", Studio: "MADHOUSE", Director: "斋藤圭一郎",
	}}}}
	resp, err := h.GetMediaDetail(context.Background(), api.GetMediaDetailRequestObject{MediaType: api.MediaTypeAnime, Id: 1})
	if err != nil {
		t.Fatalf("不该出错: %v", err)
	}
	out := api.MediaDetail(resp.(api.GetMediaDetail200JSONResponse))
	if len(out.Facets) != 1 || out.Facets[0].Field != api.FacetFieldStudio {
		t.Fatalf("只应剩工作室 chip, 实际 %+v", out.Facets)
	}
	if out.Info == nil || out.Credits == nil || out.AltTitles == nil {
		t.Fatalf("资料 / 演职员 / 别名应进响应, 实际 %+v", out)
	}
	if out.Tagline != nil {
		t.Fatalf("没有宣传语时应省略, 实际 %q", *out.Tagline)
	}
}

type profileFakeDrama struct {
	dramav1connect.DramaServiceClient
}

func (profileFakeDrama) GetByID(context.Context, *connect.Request[dramav1.GetByIDRequest]) (*connect.Response[dramav1.GetByIDResponse], error) {
	return connect.NewResponse(&dramav1.GetByIDResponse{Detail: &dramav1.DramaDetail{Drama: &dramav1.Drama{Id: 2, TitleCn: "x"}}}), nil
}

// 资料全空时整个省略 (⛔ 不发空数组)。
func Test详情接线_资料全空时省略(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Drama: profileFakeDrama{}}}
	resp, err := h.GetMediaDetail(context.Background(), api.GetMediaDetailRequestObject{MediaType: api.MediaTypeDrama, Id: 2})
	if err != nil {
		t.Fatal(err)
	}
	out := api.MediaDetail(resp.(api.GetMediaDetail200JSONResponse))
	if out.Info != nil || out.Credits != nil || out.AltTitles != nil || out.Tagline != nil {
		t.Fatalf("全空时四项都应省略, 实际 %+v", out)
	}
}
