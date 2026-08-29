package shared

import "gorm.io/gorm"

// DetailOnlyColumns 是【只有详情场景需要】的大字段, 列表查询一律不取。
//
// 目前只有 description (剧情简介)。实测 anime 单条列表项 1178 字节, 其中 description
// 占 560 字节 —— 接近一半的载荷, 而列表卡片根本不显示它。
//
// 为什么值得专门处理: 一次列表请求返回 20 条 = 20 份简介, 用户至多点开其中 1 条详情。
// 也就是说这部分数据有约 95% 是白拉的, 而它在链路上要被处理四次 ——
// DB 读出 → media 编码 protobuf → gateway 解码 → gateway 编码 JSON。
// 压测实测 gateway 的 CPU 与响应体大小成正比 (0.032 millicore/KB), 载荷砍半 = 成本砍半。
var DetailOnlyColumns = []string{"description"}

// OmitDetailOnly 从查询中剔除 DetailOnlyColumns。
//
// ⚠️ 用它查出来的 model, Description 字段恒为空字符串 —— 这是刻意的, 不是 bug。
// protobuf 不序列化空字符串, 所以这些字段在 gRPC 线上占 0 字节。
// 需要简介的场景 (详情) 走 GetByID, 那条路径不经过本函数。
func OmitDetailOnly(db *gorm.DB) *gorm.DB {
	return db.Omit(DetailOnlyColumns...)
}
