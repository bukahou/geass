package middleware

import (
	"slices"

	"github.com/bukahou/geass/internal/mediatype"
)

// 哪几类作品私密登记在 internal/mediatype, 按路径前缀拦的名单写在环境变量里 —— 两边不在一处, 所以启动时核对。
// 相关作品这类接口的处理函数里没有另设门禁, 名单漏一类就是没登录也能看。

// privateTypesInV1 v1 接口里有自己一组路径的私密类型。
//
//mediatype:except anime drama movie album song voice -- 前五类公开; v1 不再加新类型, 音声只在 v2
var privateTypesInV1 = []string{mediatype.AV, mediatype.UraAnime, mediatype.Threed, mediatype.Clip}

// privatePaths 必须有 content:adult 才进得去的路径 (连同它下面的全部子路径)。
func privatePaths() []string {
	var out []string
	for _, k := range mediatype.Private() {
		out = append(out, "/api/v2/browse/"+k.PublicName)
		if slices.Contains(privateTypesInV1, k.Name) {
			out = append(out, "/api/"+k.PublicName)
		}
	}
	return out
}

// OpenPrivatePaths 私密类型自己的路径里, 按现在的配置没有权限也进得去的那些。正常时为空。
// 公开名单先于权限判断, 所以私密路径落进公开名单时也算没拦住。
func (m *RESTAuthMiddleware) OpenPrivatePaths() []string {
	return slices.DeleteFunc(privatePaths(), func(path string) bool {
		return !m.isPublic(path) && hasAnyPrefix(path, m.adultPrefixes)
	})
}
