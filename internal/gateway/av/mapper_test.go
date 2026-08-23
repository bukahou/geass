package av

import (
	"testing"

	avv1 "github.com/bukahou/geass-v3/gen/media/av/v1"
)

// protojson 会把空 repeated 省略成 nil; 对外契约 (OpenAPI required) 要求 stillUrls / tagIds
// 稳定为 [] 而非 null, 否则前端 detail.stillUrls.length 直接炸。
func TestToAvDetailDTO_EmptyListsAreNeverNil(t *testing.T) {
	cases := map[string]*avv1.AVDetail{
		"下游返回 nil":        nil,
		"字段全空":           {Av: &avv1.AV{Id: 1}},
		"显式空切片":          {Av: &avv1.AV{Id: 1}, TagIds: []int64{}, StillUrls: []string{}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			got := toAvDetailDTO(in)
			if got.TagIds == nil || got.StillUrls == nil {
				t.Fatalf("tagIds=%#v stillUrls=%#v, 期望均为非 nil 空切片", got.TagIds, got.StillUrls)
			}
		})
	}
}

func TestToAvDTO_NewFieldsPassThrough(t *testing.T) {
	got := toAvDTO(&avv1.AV{
		Id: 118, Code: "PPPD-513", TitleEn: "en", Label: "OPPAI", Series: "S", Director: "D",
	})
	for field, v := range map[string]*string{"titleEn": got.TitleEn, "label": got.Label, "series": got.Series, "director": got.Director} {
		if v == nil || *v == "" {
			t.Fatalf("%s 未透传", field)
		}
	}
}
