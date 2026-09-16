package shared

import (
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ 这一条守的是那个"只差一个下划线"的翻译:
// 漏了它, 里番的收藏与历史会静默地一条都存不进去, 而其它类型全正常。
func Test类型翻译_里番带下划线(t *testing.T) {
	if got := DownstreamMediaType(api.MediaTypeUraanime); got != "ura_anime" {
		t.Fatalf("uraanime 下游应为 ura_anime, 实际 %q", got)
	}
	if got := ContractMediaType("ura_anime"); got != api.MediaTypeUraanime {
		t.Fatalf("ura_anime 应翻回 uraanime, 实际 %q", got)
	}
}

// 往返一致 —— 顺带证明逆表确实是正表翻过来的。
func Test类型翻译_往返一致(t *testing.T) {
	for _, mt := range []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice, api.MediaTypeSong,
	} {
		d := DownstreamMediaType(mt)
		if d == "" {
			t.Fatalf("%s 没有下游写法", mt)
		}
		if back := ContractMediaType(d); back != mt {
			t.Fatalf("%s → %s → %s, 往返不一致", mt, d, back)
		}
	}
}

// 认不出来的一律返回空 —— 调用方据此拒绝/跳过, ⛔ 不能透传出去。
func Test类型翻译_未知值返回空(t *testing.T) {
	if got := DownstreamMediaType(api.MediaType("nope")); got != "" {
		t.Fatalf("未知契约类型应返回空串, 实际 %q", got)
	}
	if got := ContractMediaType("uraanime"); got != "" {
		// ⚠️ 对照: 契约写法【不是】合法的下游写法。若这里通过, 说明翻译表被
		// 写成了"两种写法都收", 那样漏翻的地方就再也暴露不出来了。
		t.Fatalf("契约写法不应被当成下游写法, 实际 %q", got)
	}
	if got := OptDownstreamMediaType(nil); got != "" {
		t.Fatalf("nil 过滤器应为空串 (下游语义=全部类型), 实际 %q", got)
	}
}

// ⭐ 契约枚举与网关翻译表【必须一一对应】。
//
// ⚠️ 2026-09-10 iOS 报了一个"契约在撒谎"的问题, 根因就是这两者对不上:
// 契约的 MediaType 里有 track, 而翻译表里没有 ⇒ 传 track 的请求在网关就 400,
// 而客户端从契约上看它是合法值。
// ⛔ 一个永远失败的枚举值比没有它更糟: 只能靠 400 才发现。
//
// 这条测试让这类漂移在 CI 里失败, 而不是在客户端。
func Test契约枚举_每个值都能翻成下游写法(t *testing.T) {
	// ⚠️ 这份清单必须与 api/openapi/gateway-v2.yaml 的 MediaType 枚举一致。
	// 改契约时这里要一起改 —— 而"忘了改"正是这条测试要抓的东西。
	contract := []api.MediaType{
		api.MediaTypeAnime, api.MediaTypeDrama, api.MediaTypeMovie, api.MediaTypeAlbum,
		api.MediaTypeAv, api.MediaTypeUraanime, api.MediaTypeThreed, api.MediaTypeClip, api.MediaTypeVoice, api.MediaTypeSong,
	}
	for _, mt := range contract {
		if DownstreamMediaType(mt) == "" {
			t.Fatalf("契约里有 %s 但翻译表里没有 —— 传它的请求会在网关 400", mt)
		}
	}
	if len(toDownstream) != len(contract) {
		t.Fatalf("翻译表有 %d 项, 契约有 %d 个值 —— 两者必须一一对应",
			len(toDownstream), len(contract))
	}
}
