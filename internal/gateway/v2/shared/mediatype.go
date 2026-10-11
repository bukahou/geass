package shared

import (
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// mediaType 的两种写法。
//
// ⚠️⚠️ 契约与下游【不一致】, 且只差一个下划线:
//
//	契约 (v2 枚举)   uraanime
//	下游 (DB enum)   ura_anime
//
// ⛔ 这不是可以"顺手统一"的东西: 下划线那个写死在 favorites / history 两张表的
// ENUM 里 (以及 Java 时代就有的存量数据)。改 DB 要迁移全部历史行, 而改契约
// 会让 v2 的枚举里混进一个下划线风格的值。⇒ 在网关这一层翻译, 两边各自干净。
//
// ⚠️ 翻译【只在这里发生】。任何地方看到手写的 "ura_anime" 字面量都是漏网 ——
// 漏了的症状是: 里番的收藏/历史静默地一条也存不进去 (下游按非法 mediaType 拒绝),
// 而其它类型全都正常, 所以很难注意到。
var toDownstream = map[api.MediaType]string{
	api.MediaTypeAnime:    "anime",
	api.MediaTypeDrama:    "drama",
	api.MediaTypeMovie:    "movie",
	api.MediaTypeAlbum:    "album",
	api.MediaTypeAv:       "av",
	api.MediaTypeUraanime: "ura_anime",
	api.MediaTypeThreed:   "threed",
	api.MediaTypeClip:     "clip",
	// ⚠️ voice 有翻译但下游 history / favorite / library 的白名单里【没有】它 ⇒
	// /me/* 传 voice 由下游拒绝 (400)。这一版不做收藏与续播, 是有意的。
	api.MediaTypeVoice: "voice",
	// ⚠️ song 同 voice: 有翻译但下游 history / favorite 白名单里没有它 ⇒ /me/* 传 song
	// 由下游拒绝 (400)。音乐没有播放历史是既有的业务约定, 与 album 一致。
	api.MediaTypeSong: "song",
}

// fromDownstream 是 toDownstream 的逆表, init 里翻转 —— ⛔ 不手写第二份,
// 两份手写表迟早会有一边漏改。
var fromDownstream = func() map[string]api.MediaType {
	m := make(map[string]api.MediaType, len(toDownstream))
	for k, v := range toDownstream {
		m[v] = k
	}
	return m
}()

// DownstreamMediaType 把契约枚举翻译成下游 (history / favorite) 用的字符串。
// 返回空串表示该类型下游不支持 —— 调用方应据此拒绝, ⛔ 不要透传空串。
func DownstreamMediaType(mt api.MediaType) string { return toDownstream[mt] }

// ContractMediaType 把下游字符串翻回契约枚举。
// 认不出来时返回空枚举, 调用方应跳过该条 (存量脏数据不该让整页 500)。
func ContractMediaType(s string) api.MediaType { return fromDownstream[s] }

// OptDownstreamMediaType 用于"可选的类型过滤器": nil → 空串 (下游语义 = 全部类型)。
func OptDownstreamMediaType(mt *api.MediaType) string {
	if mt == nil {
		return ""
	}
	return toDownstream[*mt]
}

// BadRequest 统一 400 —— v2 各 feature 包共用。
func BadRequest(msg string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msg))
}
