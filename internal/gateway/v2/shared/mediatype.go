package shared

import (
	"errors"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/mediatype"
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
// 两种写法登记在 internal/mediatype, 翻译【只在这里发生】。漏翻的症状是: 里番的收藏 / 历史静默地
// 一条也存不进去 (下游按非法 mediaType 拒绝), 而其它类型全都正常, 所以很难注意到。

// DownstreamMediaType 把契约枚举翻译成下游 (history / favorite) 用的字符串。
// 返回空串 = 不认识的类型 —— 调用方应据此拒绝, ⛔ 不要透传空串。
// ⚠️ 有翻译不等于下游收: 各服务收哪几类由它们自己的白名单判断 (音乐没有历史与收藏), 不收的由下游拒绝 (400)。
func DownstreamMediaType(mt api.MediaType) string {
	kind, _ := mediatype.FindPublic(string(mt))
	return kind.Name
}

// ContractMediaType 把下游字符串翻回契约枚举。
// 认不出来时返回空枚举, 调用方应跳过该条 (存量脏数据不该让整页 500)。
func ContractMediaType(s string) api.MediaType {
	kind, _ := mediatype.Find(s)
	return api.MediaType(kind.PublicName)
}

// OptDownstreamMediaType 用于"可选的类型过滤器": nil → 空串 (下游语义 = 全部类型)。
func OptDownstreamMediaType(mt *api.MediaType) string {
	if mt == nil {
		return ""
	}
	return DownstreamMediaType(*mt)
}

// BadRequest 统一 400 —— v2 各 feature 包共用。
func BadRequest(msg string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msg))
}
