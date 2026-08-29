// Package shared 提供 gateway BFF 各资源共用的横切工具。
//
// 只放跨资源的纯工具型代码 (分页归一化等), **不放业务逻辑与领域规则** ——
// 后者属于底层模块 (CLAUDE.md #11: 网关只做流量编排)。
package shared

// 分页边界。
//
// MaxPageSize 是硬上限: 此前 10 个资源的 resolvePage 各自复制了一份"只取下界不设上限"
// 的实现, 于是 pageSize=100000 会被原样带到 DB (实测 /api/anime/query 接受该值)。
// 媒体量小时无感, 但这是个**无需认证即可触发**的放大器 —— 全表扫描 + 大结果集序列化。
//
// 上限取 50 而非 100, 是压测实测定的, 不是拍的:
//   - pageSize=100 的响应体约 76KB, 在 ~130 req/s 下把 gateway 打到 OOMKilled
//     (exitCode 137, 内存 limit 256Mi)。BFF 要把整个响应体物化三遍
//     (protobuf 解码 → DTO 结构体 → JSON 缓冲), 内存 ≈ 载荷 × 并发。
//   - 前端实际用到的最大值是 40 (grep web/src: 10/20/24/30/40)。
//     → 50 既盖住全部正当用途, 又把最坏载荷砍半。要往上调之前先看 gateway 的内存 limit。
const (
	DefaultPage     int32 = 1
	DefaultPageSize int32 = 20
	MaxPageSize     int32 = 50
)

// ResolvePage 归一化分页参数: 缺省补默认值, 超上限截断。
//
// 取代原先散在 10 个 gateway service 里的同名私有函数 —— 那 10 份除了都缺上限之外
// 完全相同, 任何一处要加 cap 都得改 10 遍。
func ResolvePage(page, pageSize *int32) (int32, int32) {
	p := DefaultPage
	if page != nil && *page > 0 {
		p = *page
	}

	ps := DefaultPageSize
	if pageSize != nil && *pageSize > 0 {
		ps = *pageSize
	}
	if ps > MaxPageSize {
		ps = MaxPageSize
	}
	return p, ps
}
