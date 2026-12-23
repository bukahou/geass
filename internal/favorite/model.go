// Package favorite 实现用户收藏与评分的三层架构 (收藏: favorites 表; 评分 1–5 星: ratings 表, 见 rating*.go)。
//
// 跟 history 服务的核心差异:
//   - 表无进度字段 (只存收藏关系)
//   - DB 有 UNIQUE (user_id, media_type, media_id) 兜底防重复
//   - 业务焦点是 Add / Remove / BatchCheck (心形按钮 + 列表卡片)
//
// 跟 history 共享:
//   - user_id 走 metadata
//   - mediaType 白名单 (见下面的 validMediaTypes; 不含音乐)
//   - Service-side enrich (调 media 各 subservice)
//   - Layer 派目录布局
package favorite

import (
	"time"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
)

// Favorite 对应 DB 表 geass_v2.favorites。
type Favorite struct {
	ID        int64      `gorm:"column:id;primaryKey"`
	UserID    binuuid.ID `gorm:"column:user_id"`
	MediaType string     `gorm:"column:media_type"`
	MediaID   int64      `gorm:"column:media_id"`
	CreatedAt time.Time  `gorm:"column:created_at;autoCreateTime"`
}

// TableName 显式指定 DB 表名 (复数 favorites)。
func (Favorite) TableName() string { return "favorites" }

// validMediaTypes 能收藏的类型 (与 history 相同)。
// 音声 (voice) 收藏的单位是单集 (一个 voice id); ⛔ 不做系列收藏, 也不拿第一集冒充系列。
//
//mediatype:except album song -- 音乐不收藏
var validMediaTypes = map[string]bool{
	mediatype.Anime:    true,
	mediatype.AV:       true,
	mediatype.UraAnime: true,
	mediatype.Drama:    true,
	mediatype.Threed:   true,
	mediatype.Clip:     true,
	mediatype.Movie:    true,
	mediatype.Voice:    true,
}

// IsValidMediaType 检查 mediaType 是否在白名单。
func IsValidMediaType(mt string) bool {
	return validMediaTypes[mt]
}
