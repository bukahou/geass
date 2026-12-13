package browse

import (
	"context"
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⭐ 相关的组名 = 「同一」+ shared.FacetLabel (与详情 chip、筛选项同一张叫法表); 题材组是「同题材」。
// 组名由 buildGroups 按 (类型, 维度) 派生, handler 里没有写组名的地方; 这里把各类用到的组合逐个核对,
// 并钉住几处已定的叫法。
func Test相关_组名由叫法表派生(t *testing.T) {
	one := func(context.Context) ([]api.MediaCard, error) { return []api.MediaCard{{MediaId: 99}}, nil }
	for _, c := range []struct {
		mt   api.MediaType
		f    api.FacetField
		want string
	}{
		{api.MediaTypeAnime, api.FacetFieldSeason, "同一季度"},
		{api.MediaTypeAnime, api.FacetFieldStudio, "同一工作室"},
		{api.MediaTypeMovie, api.FacetFieldActor, "同一主演"},
		{api.MediaTypeMovie, api.FacetFieldDirector, "同一导演"},
		{api.MediaTypeMovie, api.FacetFieldCountry, "同一国家/地区"},
		{api.MediaTypeDrama, api.FacetFieldCountry, "同一国家/地区"},
		{api.MediaTypeAv, api.FacetFieldActress, "同一主演"},
		{api.MediaTypeAv, api.FacetFieldMaker, "同一厂牌"},
		{api.MediaTypeUraanime, api.FacetFieldMaker, "同一制作"},
		{api.MediaTypeThreed, api.FacetFieldStudio, "同一社团"},
		{api.MediaTypeAlbum, api.FacetFieldArtist, "同一歌手"},
		{api.MediaTypeAlbum, api.FacetFieldCategory, "同一分类"},
		{api.MediaTypeAv, api.FacetFieldTag, "同题材"},
		{api.MediaTypeVoice, api.FacetFieldTag, "同题材"},
	} {
		out, err := buildGroups(context.Background(), 1, []group{{key: "k", value: "v", field: c.f, typ: c.mt, fetch: one}})
		if err != nil || len(out.Groups) != 1 {
			t.Fatalf("%s+%s: %v %+v", c.mt, c.f, err, out)
		}
		got := out.Groups[0].Label
		if got != c.want {
			t.Errorf("%s+%s 组名应 %q, 实际 %q", c.mt, c.f, c.want, got)
		}
		if c.f != api.FacetFieldTag && got != "同一"+shared.FacetLabel(c.mt, c.f) {
			t.Errorf("%s+%s 组名 %q 不是「同一」+ 叫法表 (%q)", c.mt, c.f, got, shared.FacetLabel(c.mt, c.f))
		}
	}
}

// 接线: 走真的 handler (movie 四组), 每个维度组的名字都等于「同一」+ 它自己 facet 的叫法。
func Test相关_handler出的组名按表(t *testing.T) {
	h := &Handler{media: &client.MediaClients{Movie: &fakeMovieRelated{}, Tag: fakeTagNames{}}}
	out, err := h.GetMovieRelated(context.Background(), api.GetMovieRelatedRequestObject{Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	groups := out.(api.GetMovieRelated200JSONResponse).Groups
	if len(groups) != 4 {
		t.Fatalf("应有 4 组, 实际 %d", len(groups))
	}
	for _, g := range groups {
		want := "同题材"
		if g.Facet.Field != api.FacetFieldTag {
			want = "同一" + shared.FacetLabel(g.Facet.MediaType, g.Facet.Field)
		}
		if g.Label != want {
			t.Errorf("%s 组名应 %q, 实际 %q", g.Key, want, g.Label)
		}
	}
}
