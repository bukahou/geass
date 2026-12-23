package browse

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⭐ 这一组守的是网关前缀门禁【够不着】的那个洞:
// /api/v2/browse/by-facet 把 mediaType 写在查询参数里, 路径与非成人请求完全相同,
// 所以 REST_ROLE_PREFIXES 挡不住它 —— 门禁只能在 handler 里。
//
// ⚠️ 用例刻意选【该类型不支持的 field】(av+country / anime+actress):
// 这样调用不会走到下游, 断言仍能区分"被门禁拦住"(permission_denied)
// 与"通过门禁后因参数不支持而拒绝"(invalid_argument)。
// ⛔ 若两种情况返回同一个码, 这个测试就等于没断言。
func code(t *testing.T, err error) connect.Code {
	t.Helper()
	if err == nil {
		t.Fatal("期望返回错误, 实际为 nil")
	}
	return connect.CodeOf(err)
}

func facetReq(mt api.MediaType, f api.FacetField) api.BrowseByFacetRequestObject {
	return api.BrowseByFacetRequestObject{Params: api.BrowseByFacetParams{
		MediaType: mt, Field: f, Value: "x",
	}}
}

func Test门禁_无权者取成人维度被拒(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice,
	} {
		ctx := shared.WithPermissionSet(context.Background()) // 登录但无 content:adult
		_, err := h.BrowseByFacet(ctx, facetReq(mt, api.FacetFieldTag))
		if got := code(t, err); got != connect.CodePermissionDenied {
			t.Fatalf("%s: 期望 permission_denied, 实际 %s", mt, got)
		}
	}
}

// 阳性对照 ①: 有权限时【不是】被门禁拦下 ——
// 换成该类型不支持的 field, 错误码必须是 invalid_argument。
func Test门禁_有权者可通过(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	_, err := h.BrowseByFacet(ctx, facetReq(api.MediaTypeAv, api.FacetFieldCountry))
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("有 content:adult 时不该被门禁拦下, 实际 %s", got)
	}
}

// 阳性对照 ②: 非成人类型不受门禁影响 —— 无权限也应走到参数校验。
func Test门禁_非成人类型不受影响(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background())
	_, err := h.BrowseByFacet(ctx, facetReq(api.MediaTypeAnime, api.FacetFieldActress))
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("anime 不该被成人门禁拦下, 实际 %s", got)
	}
}

// ⚠️ adultTypes 是 library / search / by-facet 三处的共同依据, 也与网关
// REST_ROLE_PREFIXES 一一对应。少一个 = 那个类型的内容对所有登录用户可见。
func Test门禁_成人类型清单不缺项(t *testing.T) {
	want := []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice,
	}
	for _, mt := range want {
		if !shared.IsAdultType(mt) {
			t.Fatalf("%s 应在 adultTypes 里 (同时要在网关 REST_ROLE_PREFIXES 里)", mt)
		}
	}
	if shared.AdultTypeCount() != len(want) {
		t.Fatalf("adultTypes 有 %d 项, 期望 %d —— 新增项必须同步网关配置", shared.AdultTypeCount(), len(want))
	}
	// 对照: 非成人类型不得混进来。
	for _, mt := range []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
	} {
		if shared.IsAdultType(mt) {
			t.Fatalf("%s 被误标为成人类型, 会让正常内容对无权用户消失", mt)
		}
	}
}

// ⭐ 片库目录第一行要显示「5 部在追 · 更新 2」。
// ⛔ 取不到时必须【省略】这两个字段而不是发 0 —— 0 会被客户端显示成
// "你一部都没在追", 那是【错误信息】而不是缺失; 未登录与"没追过"在 UI 上是两回事。
func Test片库目录_追番数取不到时省略而非零(t *testing.T) {
	h := &Handler{} // lib 为 nil ⇒ 问不出来
	follows, updates, _ := h.followCounts(context.Background())
	if follows != nil || updates != nil {
		t.Fatalf("问不出来时应返回 nil (调用方据此省略字段), 实际 %v / %v", follows, updates)
	}
}

// ⭐ 推荐维度的取舍【依据实测分布】, ⛔ 不依据"字段存不存在"或"端点有没有"。
// 这条测试把两端的判据都钉住 —— 两种失败都不构成"相关":
//
//	· 平均取值下作品太少 (动漫同导演 1.2 部/人) ⇒ 点进去只有自己
//	· 一个取值覆盖整个分类 (短剧 actors 全 50 部同一人) ⇒ 什么都给等于什么都没说
func Test推荐维度_byFacet支持季度(t *testing.T) {
	h := &Handler{} // media 为 nil
	ctx := shared.WithPermissionSet(context.Background())

	// ⭐ 判据: 受支持的组合会【走到取数】(media 为 nil ⇒ panic),
	// 不受支持的组合在路由表末尾返回 invalid_argument。
	// ⚠️ 用 panic 当信号看着别扭, 但它恰恰证明了"这条组合确实有下游路径" ——
	// ⛔ 换成"没报 400 就算通过"的话, 路由表少一条时测试仍会绿。
	supported := func(mt api.MediaType, f api.FacetField) (reached bool) {
		defer func() { reached = recover() != nil }()
		_, err := h.fetchFacet(ctx, mt, f, "2026夏", nil, noAlbumGroup, 1, 10)
		_ = err
		return false
	}

	if !supported(api.MediaTypeAnime, api.FacetFieldSeason) {
		t.Fatal("anime + season 应当是受支持的组合 (它是本类型分布最好的维度)")
	}
	// 对照: 别的类型没有季度 —— 应当落到路由表末尾的 400, ⛔ 而不是也走到取数。
	if supported(api.MediaTypeMovie, api.FacetFieldSeason) {
		t.Fatal("movie 没有季度维度, 不该有下游路径")
	}
	if _, err := h.fetchFacet(ctx, api.MediaTypeMovie, api.FacetFieldSeason, "x", nil, noAlbumGroup, 1, 10); err == nil ||
		connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("movie + season 应报 invalid_argument, 实际 %v", err)
	}
}

// ⛔ 标签清单本身就是信息 ——「库里有哪些题材的 av」不该对无权者可见。
// ⚠️ 与 by-facet 同一处判据表, 而且门禁必须在【取数之前】(media 为 nil 时不 panic 就是证据)。
func Test标签清单_成人类型需要权限(t *testing.T) {
	h := &Handler{}
	for _, mt := range []api.MediaType{
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice,
	} {
		ctx := shared.WithPermissionSet(context.Background())
		_, err := h.ListMediaTags(ctx, api.ListMediaTagsRequestObject{MediaType: mt})
		if got := code(t, err); got != connect.CodePermissionDenied {
			t.Fatalf("%s: 期望 permission_denied, 实际 %s", mt, got)
		}
	}
}

// ⚠️ album / track 没有标签表 —— 返回 400 而不是空列表。
// ⛔ 空列表会让客户端以为"这个类型确实没有标签", 而实际是它根本没有这个维度,
// 于是片库那一页会安静地空着而不是报错。
func Test标签清单_无标签维度的类型报400(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background())
	_, err := h.fetchTagCounts(ctx, api.MediaTypeAlbum, 10, "")
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("album 没有标签表, 期望 invalid_argument, 实际 %s", got)
	}
}

// ⭐⭐ 这一组守的是「同题材」那一组【能不能被点回来】。
//
// 2026-09-12 之前它点不回来: Facet.value 装的是 tagLabel() 拼的名字串,
// 带回 by-facet 只会得到 400。而 tagIDs 只吃一个数字 id,
// 于是 Facet.values 里的那五个 id 【没有任何端点能消费】。

func TestTagIDs_吃逗号分隔的多个id(t *testing.T) {
	ids, err := tagIDs("1,5,14")
	if err != nil {
		t.Fatalf("多 tag 应当被接受: %v", err)
	}
	if len(ids) != 3 || ids[0] != 1 || ids[1] != 5 || ids[2] != 14 {
		t.Fatalf("解析结果不对: %v", ids)
	}
}

func TestTagIDs_单个id仍然是合法的(t *testing.T) {
	ids, err := tagIDs("7")
	if err != nil || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("单 tag 是 len==1 的特例, 不该回归: %v %v", ids, err)
	}
}

func TestTagIDs_空白被容忍(t *testing.T) {
	ids, err := tagIDs("1, 5 ,14")
	if err != nil || len(ids) != 3 {
		t.Fatalf("逗号旁的空白不该让整条查询失败: %v %v", ids, err)
	}
}

// ⭐ 重复 id 必须在入口去掉。
//
// 下游判 AND 用的是 HAVING COUNT(DISTINCT tag_id) = len(tagIDs) ——
// 传 "1,1" 的话 len==2 而 DISTINCT 最多到 1, 条件【永远不可能成立】,
// 结果是安静地返回空集, ⛔ 没有任何报错。这正是本仓最不能容忍的失效形状。
//
// ⚠️ 断言钉的是【解析出哪几个 id】, ⛔ 不是"剩几个"。
// 只断言 len==2 的话, 返回 [1,9] 一样过 —— 那种断言钉住的是计数器, 不是解析器。
// (2026-09-12 Geass-Moble 指出: 我给他的 E2E 判据"200 且非空"更弱,
//
//	连"只取第一个"退化成 [1] 都测不出来。同一种病, 他那边换成了集合相等。)
func TestTagIDs_重复id被去掉_否则下游永远空集(t *testing.T) {
	ids, err := tagIDs("1,1,5")
	if err != nil {
		t.Fatalf("重复不该报错, 应当去重: %v", err)
	}
	if !sameIDs(ids, []int64{1, 5}) {
		t.Fatalf("应当解析成 [1 5], 实际 %v —— "+
			"多一个重复就会让 HAVING COUNT(DISTINCT)=len 永不成立, 查询静默返回空", ids)
	}
}

// ⭐ AND 语义与顺序无关 ⇒ "5,1" 与 "1,5" 必须是同一个集合。
// 这一条钉的是"去重靠的是值而不是位置" —— 一个按下标去重的实现能过上面那条,
// 但过不了这条。
func TestTagIDs_顺序不影响结果集(t *testing.T) {
	a, err1 := tagIDs("5,1")
	b, err2 := tagIDs("1,5")
	if err1 != nil || err2 != nil {
		t.Fatalf("都该通过: %v %v", err1, err2)
	}
	if !sameIDs(a, b) {
		t.Fatalf("顺序不该改变结果集: %v vs %v", a, b)
	}
}

// sameIDs 比较两个 id 列表是否是同一个【集合】(忽略顺序与重复)。
func sameIDs(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	set := make(map[int64]struct{}, len(got))
	for _, v := range got {
		set[v] = struct{}{}
	}
	for _, v := range want {
		if _, ok := set[v]; !ok {
			return false
		}
	}
	return len(set) == len(want)
}

// ⚠️ 断言【边界】而不是"超了会报错" —— 后者在旧实现下也成立
// (旧的只吃一个 id, 任何逗号串都因解析失败而 400), 那种断言区分不出两种原因,
// 等于没有断言。所以这里钉的是: 正好 maxFacetTags 个必须【通过】。
func TestTagIDs_上限边界_正好N个通过_超一个被拒(t *testing.T) {
	ids := make([]string, 0, maxFacetTags+1)
	for i := 1; i <= maxFacetTags+1; i++ {
		ids = append(ids, strconv.Itoa(i))
	}
	ok, err := tagIDs(strings.Join(ids[:maxFacetTags], ","))
	if err != nil || len(ok) != maxFacetTags {
		t.Fatalf("正好 %d 个应当通过: %v %v", maxFacetTags, len(ok), err)
	}
	if _, err := tagIDs(strings.Join(ids, ",")); code(t, err) != connect.CodeInvalidArgument {
		t.Fatalf("%d 个应当被拒", maxFacetTags+1)
	}
}

func TestTagIDs_非数字仍然报400(t *testing.T) {
	for _, v := range []string{"战斗", "1,战斗", "1,", ""} {
		if _, err := tagIDs(v); err == nil {
			t.Fatalf("%q 应当被拒绝 —— ⛔ 解析器一旦放宽, 空 tagIDs 会让下游 ListAll 返回【整库】", v)
		}
	}
}

// ⭐⭐ 标题必须交代总数, 否则它在骗人: 判据是全部 N 个 tag 的 AND,
// 而标题只摆得下 3 个。

func TestTagLabel_超过三个时补出总数(t *testing.T) {
	got := tagLabel([]string{"战斗", "异世界", "奇幻", "冒险", "漫画改"}, 5)
	want := "战斗 · 异世界 · 奇幻 等 5 个标签"
	if got != want {
		t.Fatalf("标题少报了筛选范围\n want %q\n got  %q", want, got)
	}
}

func TestTagLabel_正好三个时不画蛇添足(t *testing.T) {
	if got := tagLabel([]string{"古装", "喜剧", "国产"}, 3); got != "古装 · 喜剧 · 国产" {
		t.Fatalf("没有被截断就不该有后缀: %q", got)
	}
}

// ⭐ total 取自 len(tagIDs) 而非 len(names) —— tagNames 会跳过空名、
// RPC 失败时返回 nil, 两者可以不等长。拿 names 的长度当总数会【少报】,
// 那正是本次要修的毛病的小一号版本。
func TestTagLabel_名字解析不全时仍按真实总数报(t *testing.T) {
	got := tagLabel([]string{"战斗", "异世界"}, 5) // 5 个 id, 只解析出 2 个名字
	want := "战斗 · 异世界 等 5 个标签"
	if got != want {
		t.Fatalf("少报了 —— 筛选用的是 5 个 tag\n want %q\n got  %q", want, got)
	}
}

func TestTagLabel_名字全军覆没时不返回空串(t *testing.T) {
	// tag 服务挂了 ⇒ names 为 nil, 但筛选照常按 5 个 id 走。
	// ⛔ 返回空串会让 buildGroups 把整组丢掉 (它按 value=="" 判空),
	//    于是一次 tag 服务抖动变成"这部作品没有同题材" —— 静默且不可解释。
	if got := tagLabel(nil, 5); got != "5 个标签" {
		t.Fatalf("名字取不到时仍要出组: %q", got)
	}
	if got := tagLabel(nil, 0); got != "" {
		t.Fatalf("真的没有标签时才该是空串: %q", got)
	}
}
