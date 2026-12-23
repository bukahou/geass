// Package browse 是 v2 的浏览层 BFF: 片库目录、动漫季度、相关(推荐)、facet 跳转。
//
// # ⛔ 本包遵守的硬规则
//
// 一个 URL = 一个操作 = 一条固定的下游路径。
// ⇒ related 按【类型】拆成 8 个 handler, ⛔ 不做 `switch mediaType` 选 RPC。
// 八个 handler 共用 relatedBuilder 的组装逻辑与 shared 的 MediaCard mapper,
// 所以代码量与"一个带 switch 的厚 handler"相当, 只是没有 switch。
//
// # 相关 = 确定性的同维度查询, ⛔ 不是推荐算法
//
// 一个人的片库没有协同过滤的样本; "同一个女优 / 同一个工作室 / 同一组标签"
// 既准确又可解释, 而且天然可点 —— 每组自带 Facet, 点了跳到该维度的全部作品。
//
// # 维度按实测填充率定 (2026-09-08)
//
//	anime     studio 105/105 · director 105/105 · tags 105/105
//	movie     actors 56/56(全多值) · director 56/56 · tags 56/56 · country 56/56
//	drama     actors 4/4 · director 4/4 · country 4/4 · tags 4/4
//	av        actress 167/167 · maker 167/167 · tags 167/167 · ⚠️ series 62/167
//	uraanime  series 178/181 · maker 181/181 · tags 178/181  (2026-09-12 重建后实测;
//	          ⚠️ 旧记录是 series 186/186 · studio 185/186 · tags 76/186, 那批数据大部分是捏造的)
//	threed    studio 30/30 · series 10/30 · tags 30/30  (2026-10-05 数据整理后实测, raspidb)
//	clip      actors 50/50 · tags 50/50 · ⛔ maker 0/50 (该维度不可用, 未实现)
//	album     artist 74/74 · category 74/74
//
// ⚠️ 因此响应里的组是【可选】的: 某维度无数据时整组不返回 (而不是返回空数组),
// 客户端就不会渲染一个空标题。⛔ 这也是为什么契约里 groups 的键不能全部固定。
package browse

import (
	"context"
	"strconv"
	"strings"
	"sync"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// relatedMax 每组最多给多少张卡。10 张够铺满一屏横向货架, 再多客户端也不滚。
const relatedMax = 10

// group 是构造中的一个维度组。组名不在这里写, 由 relatedGroupLabel 按 (typ, field) 派生。
type group struct {
	key   string // sameStudio / sameActor / …
	value string // WHITE FOX
	field api.FacetField
	typ   api.MediaType
	// fetch 拉这一组的卡片。返回空切片 (含 nil, nil) = 该维度无结果, 或这部作品没有这个维度 ⇒ 整组不出现;
	// ⛔ 取失败必须返回 error (记降级日志), 不能也回 nil, nil。
	fetch func(ctx context.Context) ([]api.MediaCard, error)
	// values 多值维度 (tags) 的原始值, 供 Facet 带出
	values []string
}

// buildGroups 并发拉取各维度并按【固定顺序】组装。
//
// ⚠️ 顺序由调用方传入的 groups 决定, ⛔ 不按结果多少排序 ——
// "同一女优"永远在第一组是产品决定, 与它有几条无关。
//
// ⚠️ 单组失败【不拖累整体】: 该组省略 + 继续。理由与聚合端点的降级同源 ——
// 相关是锦上添花, ⛔ 不该让一个下游超时把整个作品页打成 500。
func buildGroups(ctx context.Context, self int64, gs []group) (api.RelatedResult, error) {
	results := make([][]api.MediaCard, len(gs))
	var wg sync.WaitGroup
	for i, g := range gs {
		if g.value == "" && len(g.values) == 0 {
			continue // 该维度在这部作品上没有值 (如 av.series 105/167 为空)
		}
		wg.Add(1)
		go func(i int, g group) {
			defer wg.Done()
			cards, err := g.fetch(ctx)
			if err != nil {
				shared.LogDegraded(ctx, "browse.related.group", err, "group", g.key, "media_type", string(g.typ), "self", self)
				// ⭐ 单组失败 = 该组省略, ⛔ 不取消其余组也不整体报错。
				// 相关是锦上添花, 一个下游超时不该把作品页打成 500。
				// (用 WaitGroup 而非 errgroup 正因为这里【永远不传播错误】——
				//  errgroup 的取消语义在这里是反作用。)
				return
			}
			results[i] = excludeSelf(cards, g.typ, self)
		}(i, g)
	}
	wg.Wait()

	out := api.RelatedResult{Groups: []api.RelatedGroup{}}
	for i, g := range gs {
		cards := results[i]
		if len(cards) == 0 {
			continue // ⭐ 无数据整组不出现, ⛔ 不返回空数组
		}
		if len(cards) > relatedMax {
			cards = cards[:relatedMax]
		}
		// ⭐⭐ Facet.Value 装的是【交给 by-facet 的机器值】, ⛔ 不是展示标题。
		//
		// 契约里 Facet 写着"原样交给 /browse/by-facet, 客户端不用自己拼"——
		// 而在 tag 维度上这句话曾经是【假的】: 这里过去填的是 g.value,
		// 也就是 tagLabel() 拼出来的名字串 ("战斗 · 异世界 · 奇幻"),
		// 把它带回 by-facet 只会得到 400"标签参数应为数字 id"。
		//
		// ⚠️ 根因是【一个字段兼了两份工】: 对其余九个维度, 展示值与查询值
		// 恰好是同一个东西 (工作室名既是标题也是查询条件), 于是没人发现;
		// ⭐ tag 是唯一两者不同的维度 —— 查的是 id, 显示的是名字。
		//
		// ⇒ 多值维度 (只有 tag) 用逗号拼 id 作为 Value; RelatedGroup.Value 仍是标题, 各归各位。
		// ⚠️ 演员 / 女优只按【一个人】查 (见 firstOf), Value 就是这个人 —— ⛔ 不带 values:
		// by-facet 按单个名字查, 拼起来的多人串永远查不到。
		facet := api.Facet{MediaType: g.typ, Field: g.field, Value: g.value}
		if len(g.values) > 0 {
			vs := g.values
			facet.Values = &vs
			facet.Value = strings.Join(g.values, ",")
		}
		out.Groups = append(out.Groups, api.RelatedGroup{
			Key: g.key, Label: relatedGroupLabel(g.typ, g.field), Value: g.value, Facet: facet, Items: cards,
		})
	}
	return out, nil
}

// relatedGroupLabel 组名: 维度组 = 「同一」+ 这一类下维度的叫法 (shared.FacetLabel, 与详情 chip、筛选项同一张表);
// 题材组叫「同题材」(它是一组标签的交集, 不是某一个取值)。
func relatedGroupLabel(mt api.MediaType, f api.FacetField) string {
	if f == api.FacetFieldTag {
		return "同题材"
	}
	return "同一" + shared.FacetLabel(mt, f)
}

// excludeSelf 从结果里剔除当前作品自身 —— "相关"里出现自己是没有意义的。
func excludeSelf(cards []api.MediaCard, typ api.MediaType, self int64) []api.MediaCard {
	out := cards[:0]
	for _, c := range cards {
		if c.MediaType == typ && c.MediaId == self {
			continue
		}
		out = append(out, c)
	}
	return out
}

// firstOf 取逗号分隔字符串的第一个值。
//
// ⚠️ 实测 movie.actors 是 56/56 全多值的逗号串 (如 "马龙·白兰度,阿尔·帕西诺,…"),
// 而"同主演"只能按【一个】演员查。取第一个 = 取主演, 与海报署名顺序一致。
// ⛔ 不要取全部再 OR —— 那会让"相关"退化成"随便什么合演过的片"。
//
// 同时去掉两侧空白: 实测 av.actress 的多值串是 "鷲尾めい, 凪ひかる" (逗号后有空格)。
func firstOf(s string) string {
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, ",，"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// tagLabelShow 标题里最多摆几个标签名。再多一行放不下, 余量靠"等 N 个"交代。
const tagLabelShow = 3

// tagLabel 把标签名拼成一个可读的组值, 如 "异世界 · 轮回 等 5 个标签"。
//
// # ⭐ 标题必须交代总数 —— 否则它在骗人
//
// 筛选判据是【全部 N 个 tag 的 AND】(下游 HAVING COUNT(DISTINCT tag_id) = N),
// 而标题只摆得下 3 个。用户看到"战斗 · 异世界 · 奇幻"会以为是这三个,
// 实际要五个全中 —— 于是"为什么只有 5 部"这件事变得无法解释。
// ⇒ 截断可以, 但【必须说出被截掉了多少】。
//
// # ⚠️ total 必须传 len(tagIDs), ⛔ 不能用 len(names)
//
// tagNames 会跳过空名, 且 RPC 失败时直接返回 nil —— 两者可以不等长。
// 拿 len(names) 当总数的话, 标题会【少报】, 而那正是本函数要修的毛病的小一号版本。
// ⇒ 数要取自筛选真正用的那份东西。
func tagLabel(names []string, total int) string {
	if len(names) == 0 {
		if total == 0 {
			return "" // 该作品没有标签 ⇒ 整组不出现 (见 buildGroups)
		}
		// 名字一个都没解析出来 (tag 服务挂了), 但筛选照常按 total 个 id 走。
		return strconv.Itoa(total) + " 个标签"
	}
	if len(names) > tagLabelShow {
		names = names[:tagLabelShow]
	}
	s := strings.Join(names, " · ")
	if total > len(names) {
		s += " 等 " + strconv.Itoa(total) + " 个标签"
	}
	return s
}

// _ 保证 shared 被引用 (mapper 在各 handler 文件里用)。
var _ = shared.OptStr

// itoa64 是 strconv.FormatInt 的短名 (本包多处用)。
func itoa64(v int64) string { return strconv.FormatInt(v, 10) }
