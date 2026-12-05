package browse

import (
	"fmt"

	musicv1 "github.com/bukahou/geass/gen/media/music/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// noAlbumGroup 不分组 —— 非专辑的取数与不带 albumGroup 的请求都传它。
const noAlbumGroup = musicv1.AlbumGroup_ALBUM_GROUP_UNSPECIFIED

// albumGroupOf 把查询参数 albumGroup 翻成下游的分组枚举。
//
// by-facet 与 {mediaType}/recent 的这个参数是两个生成类型 (取值同一个契约枚举), 所以用泛型收成一处。
//
// ⚠️ 只有专辑认这个参数: 别的类型带了它返回 400 (契约写明), ⛔ 不静默忽略 ——
// 忽略的话客户端拿到不分组的结果, 还以为是分过组的。
// ⚠️ 生成的绑定代码不校验枚举取值, 不认识的值也在这里报 400。
func albumGroupOf[T ~string](mt api.MediaType, g *T) (musicv1.AlbumGroup, error) {
	if g == nil {
		return noAlbumGroup, nil
	}
	if mt != api.MediaTypeAlbum {
		return noAlbumGroup, shared.BadRequest("albumGroup 只对专辑 (mediaType=album) 有效")
	}
	switch string(*g) {
	case string(api.BrowseByFacetParamsAlbumGroupAlbums):
		return musicv1.AlbumGroup_ALBUM_GROUP_ALBUMS, nil
	case string(api.BrowseByFacetParamsAlbumGroupSingles):
		return musicv1.AlbumGroup_ALBUM_GROUP_SINGLES, nil
	}
	return noAlbumGroup, shared.BadRequest(fmt.Sprintf("albumGroup 取值不认识: %s (可选 albums / singles)", string(*g)))
}
