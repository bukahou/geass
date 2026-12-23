package shared

import api "github.com/bukahou/geass/gen/openapi/v2"

// facetNaming 一个维度在界面上的叫法: 名字 (「主演」) 与量词 (「位」, 拼「111 位主演」)。
type facetNaming struct {
	label       string
	measureWord string
}

// facetNames 维度的叫法 (各类型通用的那一个) —— 与 facetNamesOf 合起来是唯一一份:
// 详情的 DetailFacet.label、筛选项 (filter-options) 的 facets[].label / measureWord 都从这里取,
// 契约里 DetailInfoKey 的行名由 detail 包的测试对着这张表核对。
// ⛔ 不要在别处再写维度的中文名或量词: 两份必然有一天不一致, 同一个维度在作品页和筛选条上叫两个名字。
//
// 量词空着的维度 (歌手 / 分类 / 季度) 不在任何一类的筛选项里, 用不到; 加进筛选项时先补上 (测试守着)。
// 标签与作者的量词给音声组合筛选的筛选项用 (/browse/voice/filter-options)。
var facetNames = map[api.FacetField]facetNaming{
	api.FacetFieldStudio:   {"工作室", "家"},
	api.FacetFieldDirector: {"导演", "位"},
	api.FacetFieldActor:    {"主演", "位"},
	api.FacetFieldActress:  {"主演", "位"},
	api.FacetFieldSeries:   {"系列", "个"},
	api.FacetFieldMaker:    {"厂牌", "家"},
	api.FacetFieldLabel:    {"品牌", "个"},
	api.FacetFieldCountry:  {"国家/地区", "个"},
	api.FacetFieldTag:      {"标签", "个"},
	api.FacetFieldArtist:   {label: "歌手"},
	api.FacetFieldCategory: {label: "分类"},
	api.FacetFieldSeason:   {label: "季度"},
	api.FacetFieldAuthor:   {"作者", "位"},
}

// facetNamesOf 个别类型下叫法不同的维度 (整条覆盖 facetNames: 名字换了, 量词跟着名字走)。
//
//mediatype:overrides -- 没写的叫法用 facetNames
var facetNamesOf = map[api.MediaType]map[api.FacetField]facetNaming{
	// uraanime 的 maker 列装的是发行商 (FANZA メーカー), 与 av 的「厂牌」不同名。
	api.MediaTypeUraanime: {api.FacetFieldMaker: {"制作", "家"}},
	// clip 的 actor 是出镜的人, 不分主次。
	api.MediaTypeClip: {api.FacetFieldActor: {"出演", "位"}},
	// threed 的 studio 对网友作品是作者名, 不是公司, 所以不叫「工作室」, 量词也不用「家」。
	api.MediaTypeThreed: {api.FacetFieldStudio: {"社团", "个"}},
}

func facetNamingOf(mt api.MediaType, f api.FacetField) facetNaming {
	if n, ok := facetNamesOf[mt][f]; ok {
		return n
	}
	return facetNames[f]
}

// FacetLabel 维度 f 在类型 mt 下的中文名; 表里没有时是空串。
func FacetLabel(mt api.MediaType, f api.FacetField) string {
	return facetNamingOf(mt, f).label
}

// FacetMeasureWord 维度 f 在类型 mt 下的量词 (位 / 家 / 个); 表里没有时是空串。
func FacetMeasureWord(mt api.MediaType, f api.FacetField) string {
	return facetNamingOf(mt, f).measureWord
}
