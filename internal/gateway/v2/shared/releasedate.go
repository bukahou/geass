package shared

import api "github.com/bukahou/geass/gen/openapi/v2"

// releaseDateUnreliable 发行日靠不住的类型 —— 按年份的入口 (组合筛选的年份 / 发布排序、私密年份柱图) 都不收它们,
// 卡片与作品页也不给年份、日期 (见 applyMeta 与 detail); 各处以 ReleaseDateReliable 为准 (测试逐个核对)。
//
// clip: 入库时多数记成同一天 (实测一批 44 部同一个发行日), 按它排或按年筛等于按入库批次。
//
//mediatype:overrides -- 没写的类型发行日可靠
var releaseDateUnreliable = map[api.MediaType]bool{
	api.MediaTypeClip: true,
}

// ReleaseDateReliable 这一类的发行日能不能给人看, 以及用来排序、按年筛、画年份分布。
func ReleaseDateReliable(mt api.MediaType) bool { return !releaseDateUnreliable[mt] }
