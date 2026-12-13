package detail

import (
	"os"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	animev1 "github.com/bukahou/geass/gen/media/anime/v1"
	avv1 "github.com/bukahou/geass/gen/media/av/v1"
	clipv1 "github.com/bukahou/geass/gen/media/clip/v1"
	dramav1 "github.com/bukahou/geass/gen/media/drama/v1"
	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	threedv1 "github.com/bukahou/geass/gen/media/threed/v1"
	uraanimev1 "github.com/bukahou/geass/gen/media/uraanime/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ===== 维度的叫法只有一处 =====

// ⭐ 详情 chip 的名字在出口按 shared.FacetLabel 统一填: 每个 by-facet 支持的组合都有名字, 且就是表里那一个
// (filter-options 的 facets[].label 读同一个函数) —— 同一 (类型, 维度) 只有一个叫法。
func Test维度叫法_详情chip按同一张表(t *testing.T) {
	for _, c := range shared.SupportedFacetCombos() {
		got := supportedFacets(c.MediaType, []api.DetailFacet{{Field: c.Field, Label: "调用方写的名字", Value: "v"}})
		want := shared.FacetLabel(c.MediaType, c.Field)
		if want == "" {
			t.Errorf("%s+%s 没有中文名", c.MediaType, c.Field)
		}
		if len(got) != 1 || got[0].Label != want {
			t.Errorf("%s+%s: chip 名应取表里的 %q, 实际 %+v", c.MediaType, c.Field, want, got)
		}
	}
}

// 已定的叫法 (同一个 field 在不同类型下不同名的那几处)。
func Test维度叫法_已定的名字(t *testing.T) {
	for _, c := range []struct {
		mt   api.MediaType
		f    api.FacetField
		want string
	}{
		{api.MediaTypeAv, api.FacetFieldActress, "主演"},
		{api.MediaTypeAv, api.FacetFieldMaker, "厂牌"},
		{api.MediaTypeUraanime, api.FacetFieldMaker, "制作"},
		{api.MediaTypeAv, api.FacetFieldLabel, "品牌"},
		{api.MediaTypeUraanime, api.FacetFieldLabel, "品牌"},
		{api.MediaTypeAnime, api.FacetFieldStudio, "工作室"},
		{api.MediaTypeThreed, api.FacetFieldStudio, "社团"},
		{api.MediaTypeMovie, api.FacetFieldCountry, "国家/地区"},
		{api.MediaTypeDrama, api.FacetFieldCountry, "国家/地区"},
		{api.MediaTypeMovie, api.FacetFieldActor, "主演"},
		{api.MediaTypeClip, api.FacetFieldActor, "出演"},
	} {
		if got := shared.FacetLabel(c.mt, c.f); got != c.want {
			t.Errorf("%s+%s 应叫 %q, 实际 %q", c.mt, c.f, c.want, got)
		}
	}
}

// ⭐ 契约 DetailInfoKey 说明里维度行的行名 = shared.FacetLabel (客户端按它给资料行起名)。
// 期望的那一行由各类型资料块实际出的行 + 表算出来; 改了表就要改契约那一行 (失败信息里给出整行)。
func Test维度叫法_契约DetailInfoKey与表一致(t *testing.T) {
	want := infoKeyLabelLine(t)
	b, err := os.ReadFile("../../../../api/openapi/gateway-v2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	spec := string(b)
	start := strings.Index(spec, "\n    DetailInfoKey:\n")
	end := strings.Index(spec, "\n    DetailInfoKind:\n")
	if start < 0 || end < start {
		t.Fatal("契约里找不到 DetailInfoKey 一段 (扫描规则坏了)")
	}
	if block := spec[start:end]; !strings.Contains(block, "\n          "+want+"\n") {
		t.Errorf("契约 DetailInfoKey 的维度行名与表不一致, 应有这一行 (10 个空格缩进):\n%s\n实际:\n%s", want, block)
	}
}

// infoKeyLabelLine 各类型资料块里「行的 key 也是一个维度」的行, 按 key 列出每类的叫法:
// key 名字 (类型 / 类型) · …; 同一个 key 在几类下叫法不同时用 「 / 」并列。
func infoKeyLabelLine(t *testing.T) string {
	t.Helper()
	type typed struct {
		mt   api.MediaType
		rows []api.DetailInfoRow
	}
	all := []typed{
		{api.MediaTypeAnime, animeProfile(filled(&animev1.Anime{}), "").info},
		{api.MediaTypeDrama, dramaProfile(filled(&dramav1.Drama{}), "").info},
		{api.MediaTypeMovie, movieProfile(filled(&moviev1.Movie{}), "").info},
		{api.MediaTypeAv, avProfile(filled(&avv1.AV{})).info},
		{api.MediaTypeUraanime, uraAnimeProfile(filled(&uraanimev1.UraAnime{})).info},
		{api.MediaTypeThreed, threedProfile(filled(&threedv1.Threed{})).info},
		{api.MediaTypeClip, clipProfile(filled(&clipv1.Clip{})).info},
	}
	type group struct {
		label string
		types []string
	}
	byKey := map[api.DetailInfoKey][]group{}
	for _, x := range all {
		if len(x.rows) == 0 {
			t.Fatalf("%s 的资料块一行都没有 (装置没填上)", x.mt)
		}
		for _, r := range x.rows {
			f := api.FacetField(r.Key)
			if !f.Valid() {
				continue
			}
			label := shared.FacetLabel(x.mt, f)
			if label == "" {
				t.Errorf("%s 的资料行 %s 没有中文名", x.mt, r.Key)
			}
			gs := byKey[r.Key]
			i := slices.IndexFunc(gs, func(g group) bool { return g.label == label })
			if i < 0 {
				gs, i = append(gs, group{label: label}), len(gs)
			}
			gs[i].types = append(gs[i].types, string(x.mt))
			byKey[r.Key] = gs
		}
	}
	var parts []string
	for _, k := range []api.DetailInfoKey{
		api.DetailInfoKeyStudio, api.DetailInfoKeyDirector, api.DetailInfoKeyCountry, api.DetailInfoKeyActress,
		api.DetailInfoKeyMaker, api.DetailInfoKeyLabel, api.DetailInfoKeySeries,
	} {
		gs := byKey[k]
		if len(gs) == 0 {
			t.Fatalf("没有类型出 %s 行 (装置没填上?)", k)
		}
		names := make([]string, 0, len(gs))
		for _, g := range gs {
			names = append(names, g.label+" ("+strings.Join(g.types, " / ")+")")
		}
		parts = append(parts, string(k)+" "+strings.Join(names, " / "))
		delete(byKey, k)
	}
	for k := range byKey {
		t.Errorf("资料行 %s 也是维度, 但没列进契约那一行 (加进上面的清单)", k)
	}
	return strings.Join(parts, " · ")
}

// filled 每个标量字段填一个不为空的值 (字符串 "x"、整数 2、小数 1、时间 2020-01-01), 让资料块把每一行都出出来
// (整数取 2: 集数行两集以上才出)。
func filled[T proto.Message](m T) T {
	r := m.ProtoReflect()
	fields := r.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if fd.IsList() || fd.IsMap() {
			continue
		}
		switch fd.Kind() {
		case protoreflect.StringKind:
			r.Set(fd, protoreflect.ValueOfString("x"))
		case protoreflect.Int32Kind:
			r.Set(fd, protoreflect.ValueOfInt32(2))
		case protoreflect.Int64Kind:
			r.Set(fd, protoreflect.ValueOfInt64(2))
		case protoreflect.DoubleKind:
			r.Set(fd, protoreflect.ValueOfFloat64(1))
		case protoreflect.FloatKind:
			r.Set(fd, protoreflect.ValueOfFloat32(1))
		case protoreflect.MessageKind:
			if fd.Message().FullName() == "google.protobuf.Timestamp" {
				r.Set(fd, protoreflect.ValueOfMessage(timestamppb.New(tsJST(2020, 1, 1).AsTime()).ProtoReflect()))
			}
		}
	}
	return m
}
