package shared

import api "github.com/bukahou/geass/gen/openapi/v2"

// facetLabels 维度的中文叫法 (各类型通用的那一个) —— 与 facetLabelsOf 合起来是唯一一份:
// 详情的 DetailFacet.label、筛选项 (filter-options) 的 facets[].label 都从 FacetLabel 取,
// 契约里 DetailInfoKey 的行名由 detail 包的测试对着这张表核对。
// ⛔ 不要在别处再写维度的中文名: 两份必然有一天不一致, 同一个维度在作品页和筛选条上叫两个名字。
var facetLabels = map[api.FacetField]string{
	api.FacetFieldStudio:   "工作室",
	api.FacetFieldDirector: "导演",
	api.FacetFieldActor:    "主演",
	api.FacetFieldActress:  "主演",
	api.FacetFieldSeries:   "系列",
	api.FacetFieldMaker:    "厂牌",
	api.FacetFieldLabel:    "品牌",
	api.FacetFieldCountry:  "国家 / 地区",
	api.FacetFieldTag:      "标签",
	api.FacetFieldArtist:   "歌手",
	api.FacetFieldCategory: "分类",
	api.FacetFieldSeason:   "季度",
	api.FacetFieldAuthor:   "作者",
}

// facetLabelsOf 个别类型下叫法不同的维度 (覆盖 facetLabels)。
var facetLabelsOf = map[api.MediaType]map[api.FacetField]string{
	// uraanime 的 maker 列装的是发行商 (FANZA メーカー), 与 av 的「厂牌」不同名。
	api.MediaTypeUraanime: {api.FacetFieldMaker: "制作"},
	// clip 的 actor 是出镜的人, 不分主次。
	api.MediaTypeClip: {api.FacetFieldActor: "出演"},
	// threed 的 studio 对网友作品是作者名 (日本社团作品才是社团 / 工作室)。
	api.MediaTypeThreed: {api.FacetFieldStudio: "工作室"},
}

// FacetLabel 维度 f 在类型 mt 下的中文名; 表里没有时是空串。
func FacetLabel(mt api.MediaType, f api.FacetField) string {
	if l, ok := facetLabelsOf[mt][f]; ok {
		return l
	}
	return facetLabels[f]
}
