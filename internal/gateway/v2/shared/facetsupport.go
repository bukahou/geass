package shared

import api "github.com/bukahou/geass/gen/openapi/v2"

// facetSupport 是 /browse/by-facet 支持的 (类型, 维度) 组合 —— 唯一一份。
//
// by-facet 的路由表 (browse.fetchFacet) 先查它再分发; 详情页决定「哪一行 / 哪个人可点」
// (DetailFacet、DetailInfoRow.facetField、Credit.facetField) 也查它。
// ⛔ 不要在别处再手写一份「哪些组合能跳」: 两份必然有一天不一致,
// 症状是详情页上一个点了就 400 的链接, 且没有任何报错。
//
// ⭐ 表与路由表的对应由 browse 包的测试守着: 表里每个组合 fetchFacet 都要真的去取数,
// 表外的组合一律 400。加组合 = 改这里 + 在 fetchFacet 里加分支, 少一边测试就失败。
//
//mediatype:except song -- 歌曲没有可跳的维度
var facetSupport = map[api.MediaType][]api.FacetField{
	api.MediaTypeAnime:    {api.FacetFieldStudio, api.FacetFieldSeason, api.FacetFieldTag},
	api.MediaTypeMovie:    {api.FacetFieldActor, api.FacetFieldDirector, api.FacetFieldCountry, api.FacetFieldTag},
	api.MediaTypeDrama:    {api.FacetFieldCountry, api.FacetFieldTag},
	api.MediaTypeAv:       {api.FacetFieldActress, api.FacetFieldMaker, api.FacetFieldSeries, api.FacetFieldLabel, api.FacetFieldTag},
	api.MediaTypeUraanime: {api.FacetFieldSeries, api.FacetFieldMaker, api.FacetFieldLabel, api.FacetFieldTag},
	api.MediaTypeThreed:   {api.FacetFieldStudio, api.FacetFieldSeries, api.FacetFieldTag},
	api.MediaTypeClip:     {api.FacetFieldActor, api.FacetFieldTag},
	api.MediaTypeVoice:    {api.FacetFieldSeries, api.FacetFieldAuthor, api.FacetFieldTag},
	api.MediaTypeAlbum:    {api.FacetFieldArtist, api.FacetFieldCategory},
}

// FacetSupported 报告 by-facet 是否支持 (mt, f) 这个组合。
func FacetSupported(mt api.MediaType, f api.FacetField) bool {
	for _, x := range facetSupport[mt] {
		if x == f {
			return true
		}
	}
	return false
}

// FacetFieldIfSupported 支持时返回 &f, 否则 nil —— 给契约里「有值 = 可点」的可选 facetField 用。
func FacetFieldIfSupported(mt api.MediaType, f api.FacetField) *api.FacetField {
	if !FacetSupported(mt, f) {
		return nil
	}
	return &f
}

// FacetCombo 一个 (类型, 维度) 组合。
type FacetCombo struct {
	MediaType api.MediaType
	Field     api.FacetField
}

// SupportedFacetCombos 列出表里全部组合 (供测试逐个核对路由表; 顺序不保证)。
func SupportedFacetCombos() []FacetCombo {
	out := []FacetCombo{}
	for mt, fields := range facetSupport {
		for _, f := range fields {
			out = append(out, FacetCombo{MediaType: mt, Field: f})
		}
	}
	return out
}
