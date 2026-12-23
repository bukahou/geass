package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

// Key 前缀约定 —— 全站唯一一处定义, 禁止在各资源里手拼字符串。
//
//	geass:media:opts:<资源>:<方法>     筛选器选项 (第 1 档)
//	geass:media:item:<资源>:<id>       单个作品元数据 (第 2 档, 未实现)
//	geass:media:list:<资源>:<哈希>     列表查询的 ID 列表 (第 3 档, 未实现)
//
// 分档前缀的意义在【失效粒度】: 入库新内容只需清 opts + list,
// item 可以留着 —— 已有作品的元数据没变。
const (
	prefixRoot = "geass:media:"

	// PrefixOpts 是筛选器选项档的前缀, 手动刷新按它清。
	PrefixOpts = prefixRoot + "opts:"
)

// 缓存 key 里的资源名 —— media 各资源的缓存装饰器与管理后台的「按类型清缓存」共用这一份,
// ⛔ 不各写一份: 两边名字不一致时清缓存会清 0 个却报成功 (里番在 history / 后台里叫 ura_anime)。
const (
	ResourceAnime    = "anime"
	ResourceDrama    = "drama"
	ResourceMovie    = "movie"
	ResourceAV       = "av"
	ResourceUraAnime = "uraanime"
	ResourceThreed   = "threed"
	ResourceClip     = "clip"
	ResourceTag      = "tag"
)

// OptsKey 拼筛选器选项的 key。
//
// 之所以做成函数而不是让各处 fmt.Sprintf: key 一旦写错不会报错, 只会永远未命中 ——
// 那是一种安静的失效, 监控上只表现为"命中率低", 极难定位。集中一处后拼错就是编译期能发现的事。
func OptsKey(resource, method string) string {
	return PrefixOpts + strings.ToLower(resource) + ":" + strings.ToLower(method)
}

// resourceOf 一个选项 key 属于哪个资源 (OptsKey 的逆); 不是选项档的给空串。
func resourceOf(key string) string {
	rest, ok := strings.CutPrefix(key, PrefixOpts)
	if !ok {
		return ""
	}
	resource, _, _ := strings.Cut(rest, ":")
	return resource
}

// OptsKeyArg 拼带一个字符串参数的选项 key (如 tag.ListByType 的 tagType)。
func OptsKeyArg(resource, method, arg string) string {
	return OptsKey(resource, method) + ":" + strings.ToLower(strings.TrimSpace(arg))
}

// OptsKeyIDs 拼带 ID 列表参数的选项 key。
//
// ⚠️ 必须【排序后】再算哈希: [1,2,3] 与 [3,1,2] 是同一次查询, 若不排序会算出两个
// 不同的 key —— 命中率被无声地砍掉一半, 而监控上只表现为"命中率偏低", 极难定位。
// 同理去重: 重复 ID 不改变查询结果, 却会改变 key。
func OptsKeyIDs(resource, method string, ids []int64) string {
	uniq := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	sort.Slice(uniq, func(i, j int) bool { return uniq[i] < uniq[j] })

	var b strings.Builder
	for i, id := range uniq {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(id, 10))
	}
	// 哈希而非原样拼接: ID 列表可能很长, 而 Redis key 过长既费内存又难读。
	// 取前 16 字节足够 —— 这是缓存 key 不是安全摘要, 碰撞的后果只是一次错误命中,
	// 而 2^64 的空间下它不会发生。
	sum := sha256.Sum256([]byte(b.String()))
	return OptsKey(resource, method) + ":" + hex.EncodeToString(sum[:8])
}

// PurgePrefixes 返回清除某资源缓存所需的【全部】key 前缀; resource 为空 = 整个 media 缓存。
//
// 存在的理由: 管理后台的"清缓存"直连 Redis (admin 服务不调 media, 见其 proto 头注释),
// 所以清什么前缀必须由本包给出 —— key 布局是本包的私有知识, 泄漏到 admin 里
// 就成了两处维护。⚠️ 新增缓存档 (item/list) 时必须同步补这里, 否则后台按钮
// 只清得掉 opts 档, 其余档"清过了但还在", 表现为刷新按钮时灵时不灵。
func PurgePrefixes(resource string) []string {
	if strings.TrimSpace(resource) == "" {
		return []string{prefixRoot}
	}
	return []string{PrefixOpts + strings.ToLower(strings.TrimSpace(resource)) + ":"}
}
