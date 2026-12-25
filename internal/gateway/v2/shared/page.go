package shared

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ===== 分页游标 =====
//
// # ⚠️ 为什么 browse 的游标里装的是 offset
//
// v2 契约对外一律 cursor, 理由是"时间序、会变动的列表用 offset 会跳行或重复"——
// 那条理由对 /me/* 成立 (正在看、日记、更新随时在变), 对 browse 【不成立】:
// 媒体目录在用户浏览的几十秒里不会变, offset 语义是正确的。
//
// 而下游 media 的全部 RPC 都是 page/page_size —— 本批次承诺"零下游改动",
// 所以这里【如实地】把 offset 包进不透明游标:
//   · 对客户端: 是不透明串, 与将来的 cursor-native 端点用法完全一致, 换实现不用改客户端
//   · 对服务端: 现在是 offset, 第二批起 /me/* 的新 RPC 会是真游标 (排序键 + 主键)
//
// ⛔ 不要因为"里面是 offset"就让客户端自己算 offset —— 那会把这个实现细节
// 焊死在客户端上, 将来换成真游标时所有客户端都要改。
//
// # 编码
//
// base64url(JSON)。用 JSON 而不是拼字符串, 是为了将来加字段 (排序键、时间戳)
// 时旧游标仍能解出来 —— 少一个字段就是零值, 不会解析失败。

// cursorPayload 是游标的内部结构。⛔ 客户端不得依赖它。
type cursorPayload struct {
	// Offset 已跳过的条数。browse 用。
	Offset int `json:"o,omitempty"`
	// Key 上一页最后一项的排序键 (按位置翻页的列表填, 见 position_cursor.go)。
	Key string `json:"k,omitempty"`
	// Type、ID 上一页最后一项是哪部作品, 与 Key 组成稳定的定位 (排序键相同的几项靠它分先后)。
	Type string `json:"t,omitempty"`
	ID   int64  `json:"i,omitempty"`
	// Row 上一页最后一项是哪条记录, 与 Key 组成稳定的定位 (靠记录 id 分先后的列表填它, 不填 Type、ID)。
	Row int64 `json:"r,omitempty"`
	// Query 严格分页的查询摘要 (见 StrictPageParams): 只用来比对「是不是同一查询的下一页」, ⛔ 不从这里读条件。
	Query string `json:"q,omitempty"`
}

// EncodeOffsetCursor 把 offset 编成不透明游标。offset<=0 返回空串 (契约: 无下一页则省略)。
func EncodeOffsetCursor(offset int) string {
	return encodeCursor(cursorPayload{Offset: offset})
}

// encodeCursor 把游标内容编成不透明串; offset<=0 返回空串 (没有下一页)。
func encodeCursor(p cursorPayload) string {
	if p.Offset <= 0 {
		return ""
	}
	b, err := json.Marshal(p)
	if err != nil {
		// 结构是固定的, 编不出来只可能是运行时坏了; 返回空串 = 没有下一页,
		// 比返回一个坏游标好 —— 后者会让客户端下一次请求 400。
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeOffsetCursor 解出 offset。
//
// ⚠️ 解不出来时返回 0 而不是报错: 一个坏游标 (用户手改 URL、版本换代)
// 的正确表现是"从头开始", ⛔ 不是 400 —— 那会让客户端卡在一个再也翻不动的页面上。
func DecodeOffsetCursor(cursor string) int {
	if cursor == "" {
		return 0
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0
	}
	var p cursorPayload
	if json.Unmarshal(b, &p) != nil || p.Offset < 0 || p.Offset > maxCursorOffset {
		return 0
	}
	return p.Offset
}

// ===== 分顺序的 offset 游标 =====
//
// 按 offset 切片、有几种顺序的端点 (top-facets): 默认顺序沿用不带摘要的 offset 游标 (已发出去的游标照常可用),
// 其余顺序的游标带上「是哪个查询」的摘要。一种顺序的游标拿到另一种顺序上, 翻到的是另一份列表的第 N 项 ——
// 客户端看到的是重复或漏掉, 所以报 400 而不是静默翻错。
// 摘要不含页大小: 这些端点按 offset 切片, 中途换 limit 不会翻错。

// EncodeScopedOffsetCursor 带 scope 摘要的 offset 游标; offset<=0 返回空串 (没有下一页)。
func EncodeScopedOffsetCursor(offset int, scope string) string {
	return encodeCursor(cursorPayload{Offset: offset, Query: queryDigest(scope, 0)})
}

// DecodeScopedOffsetCursor 解出 EncodeScopedOffsetCursor(…, scope) 发出的游标的 offset;
// 解不开、不带摘要 (默认顺序的游标) 或摘要不是这个 scope → 400。
func DecodeScopedOffsetCursor(cursor, scope string) (int, error) {
	p, ok := decodeCursorStrict(cursor)
	if !ok || p.Query == "" {
		return 0, BadRequest("cursor 无效: 只能用同一顺序上一页响应里的 nextCursor")
	}
	if p.Query != queryDigest(scope, 0) {
		return 0, BadRequest("cursor 与这一次的查询不符: 翻页时类型、维度、顺序都要与取上一页时相同")
	}
	return p.Offset, nil
}

// DecodeUnscopedOffsetCursor 默认顺序的游标: 与 DecodeOffsetCursor 相同 (解不开的从头开始),
// 只是带摘要的游标 (别的顺序或别的查询发出的) → 400, ⛔ 不把它的 offset 当成这份列表的。
func DecodeUnscopedOffsetCursor(cursor string) (int, error) {
	if b, err := base64.RawURLEncoding.DecodeString(cursor); err == nil {
		var p cursorPayload
		if json.Unmarshal(b, &p) == nil && p.Query != "" {
			return 0, BadRequest("cursor 与这一次的查询不符: 这是别的顺序的游标, 翻页时顺序要与取上一页时相同")
		}
	}
	return DecodeOffsetCursor(cursor), nil
}

// maxCursorOffset 游标里 offset 的上限。游标客户端可改, 超出的按坏游标处理 (从头开始);
// 上限远大于任何目录的规模, 同时保证 offset / pageSize 换算成 int32 页码不会溢出。
const maxCursorOffset = 1_000_000

// ===== limit =====

// 契约: 默认 20, 最大 50; 超过按 50 处理【不报错】——
// 客户端多要一点不是错误, 报错只会让它多写一段防御。
const (
	defaultLimit = 20
	maxLimit     = 50
)

// ResolveLimit 归一化 limit。nil / <=0 → 默认; >50 → 50。
func ResolveLimit(limit *int) int {
	return int(ClampLimit(limit, defaultLimit, maxLimit))
}

// ClampLimit 按端点自己的默认值与上限归一化 limit: nil / <=0 → def; > max → max。
// 在 int 上比较完再转 int32 —— 直接转会把 4294967296 这类值截成 0 (随后除零) 或负数。
// 超过上限按上限处理、不报错, 与 ResolveLimit 同一约定。
func ClampLimit(limit *int, def, max int) int32 {
	if limit == nil || *limit <= 0 {
		return int32(def)
	}
	if *limit > max {
		return int32(max)
	}
	return int32(*limit)
}

// PageParams 把契约的 (limit, cursor) 翻译成下游的 (page, pageSize)。
//
// ⚠️ offset 不是 pageSize 整数倍时, 下游的 page 制表达不出来 ——
// 本实现要求游标只由 NextCursor 生成 (它总是 offset+limit), 所以整除总成立。
// ⛔ 若将来允许客户端自定义 limit 后翻页 (limit 中途变), 这里要改成
// "取 ceil 后在应用层裁剪", 而不是默默算错。
func PageParams(limit *int, cursor *string) (page, pageSize int32) {
	size := ResolveLimit(limit)
	off := 0
	if cursor != nil {
		off = DecodeOffsetCursor(*cursor)
	}
	return int32(off/size) + 1, int32(size)
}

// StrictPage 严格分页的一页: 下游的 (Page, PageSize) 与生成下一页游标要用的东西。
type StrictPage struct {
	Page, PageSize int32
	offset         int
	digest         string
}

// StrictPageParams 同 PageParams, 但不合法的 limit / cursor 返回 400 (中文说明), ⛔ 不回落到默认值:
//   - limit 不给 = 20; 给了必须在 1–50 之间
//   - cursor 不给 = 第一页; 给了必须是【同一查询】上一页的 NextCursor 生成的:
//     能解开、offset > 0, 且里面的查询摘要与这一次的相同
//
// query 是这一次查询的规范串 (类型 + 归一化后的条件 + 排序), 由调用方给出; 摘要 = 它与页大小一起的哈希。
// 换了类型、条件、排序或 limit 再带旧游标, offset 就落到另一个结果集上, 那一页静默错开 —— 所以对不上就 400。
//
// ⚠️ 只给明确要求严格校验的端点用; 其余端点仍走 PageParams 的宽松约定 (坏游标从头开始、limit 越界按边界)。
func StrictPageParams(limit *int, cursor *string, query string) (StrictPage, error) {
	size := defaultLimit
	if limit != nil {
		if *limit < 1 || *limit > maxLimit {
			return StrictPage{}, BadRequest(fmt.Sprintf("limit 应在 1–%d 之间, 收到 %d", maxLimit, *limit))
		}
		size = *limit
	}
	digest := queryDigest(query, size)
	off := 0
	if cursor != nil {
		p, ok := decodeCursorStrict(*cursor)
		if !ok {
			return StrictPage{}, BadRequest("cursor 无效: 只能用上一页响应里的 nextCursor")
		}
		if p.Query != digest {
			return StrictPage{}, BadRequest("cursor 与这一次的查询不符: 翻页时类型、筛选条件、排序、limit 都要与取上一页时相同")
		}
		off = p.Offset
	}
	return StrictPage{Page: int32(off/size) + 1, PageSize: int32(size), offset: off, digest: digest}, nil
}

// NextCursor 本页拿满了 (got == PageSize) 时给出下一页游标 (带同一个查询摘要), 否则 nil (契约: 省略字段)。
func (p StrictPage) NextCursor(got int) *string {
	if got < int(p.PageSize) {
		return nil
	}
	return OptStr(encodeCursor(cursorPayload{Offset: p.offset + int(p.PageSize), Query: p.digest}))
}

// queryDigest 查询摘要: 规范串与页大小的 SHA-256 前 8 字节 (16 位十六进制)。
// 只用来认出「同一查询」, 不防伪造 —— 游标本来就是客户端可改的, 伪造的后果只是翻到同一查询的另一页。
func queryDigest(query string, size int) string {
	sum := sha256.Sum256([]byte(query + "\x00" + strconv.Itoa(size)))
	return hex.EncodeToString(sum[:8])
}

// decodeCursorStrict 解出游标; 不是 encodeCursor 生成的 (解不开、带 Key / ID、offset 越界) 时 ok=false。
func decodeCursorStrict(cursor string) (cursorPayload, bool) {
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return cursorPayload{}, false
	}
	var p cursorPayload
	if json.Unmarshal(b, &p) != nil || p.Key != "" || p.ID != 0 || p.Offset <= 0 || p.Offset > maxCursorOffset {
		return cursorPayload{}, false
	}
	return p, true
}

// NextCursor 在"本页拿满了"时给出下一页游标; 否则返回空 (契约: 省略字段)。
//
// ⚠️ 判据是 got == limit 而不是 got > 0 —— 后者会在最后一页也给出游标,
// 客户端多打一次空请求才知道到底了。
func NextCursor(limit *int, cursor *string, got int) string {
	return EncodeOffsetCursor(nextOffset(limit, cursor, got))
}

// nextOffset 下一页从第几项起; 本页没拿满 (没有下一页) 时为 0。
func nextOffset(limit *int, cursor *string, got int) int {
	size := ResolveLimit(limit)
	if got < size {
		return 0
	}
	off := 0
	if cursor != nil {
		off = DecodeOffsetCursor(*cursor)
	}
	return off + size
}

// OptStr 把空串折成 nil (契约: 没有值就省略字段, ⛔ 不发 null)。
func OptStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ===== 季度 =====
//
// DB / proto 里 season 是 "2026夏" 这样的中文串 (实测 46 个季度、零空值),
// 而契约对外是 (year:int, season:enum)。两边的翻译【只在这里】发生。
//
// ⛔ 不要在 handler 里拼中文季度串 —— 一旦有第二处, "秋"与"秋季"这种
// 差异就会开始漂移, 而它的症状是"某个季度永远查不到数据"。

var seasonCN = map[string]string{
	"winter": "冬",
	"spring": "春",
	"summer": "夏",
	"autumn": "秋",
}

var seasonEN = map[string]string{
	"冬": "winter",
	"春": "spring",
	"夏": "summer",
	"秋": "autumn",
}

// SeasonKey 把 (2026, "summer") 拼成下游认的 "2026夏"。
// season 不认识时返回空串 —— 调用方据此返回 400, ⛔ 不要拼出一个查不到的键。
func SeasonKey(year int, season string) string {
	cn, ok := seasonCN[strings.ToLower(season)]
	if !ok {
		return ""
	}
	return strconv.Itoa(year) + cn
}

// ParseSeasonKey 把 "2026夏" 拆回 (2026, "summer")。
// 解不出来返回 ok=false —— DB 里若混进别的写法, 调用方跳过该条而不是报错。
func ParseSeasonKey(key string) (year int, season string, ok bool) {
	r := []rune(key)
	if len(r) < 5 {
		return 0, "", false
	}
	y, err := strconv.Atoi(string(r[:4]))
	if err != nil {
		return 0, "", false
	}
	en, ok2 := seasonEN[string(r[4:])]
	if !ok2 {
		return 0, "", false
	}
	return y, en, true
}

// SeasonSortKey 给季度一个可比较的序 (年 × 4 + 季), 用于"新到旧"排序。
func SeasonSortKey(year int, season string) int {
	order := map[string]int{"winter": 0, "spring": 1, "summer": 2, "autumn": 3}
	return year*4 + order[strings.ToLower(season)]
}

// ErrBadSeason 是季度参数非法的错误文案 (中文, 给用户看)。
func ErrBadSeason(season string) error {
	return fmt.Errorf("季度参数不合法: %s", season)
}
