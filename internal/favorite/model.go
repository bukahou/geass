// Package favorite 实现用户收藏与评分的三层架构 (收藏: favorites 表; 评分 1–5 星: ratings 表, 见 rating*.go)。
//
// 跟 history 服务的核心差异:
//   - 表无进度字段 (只存收藏关系)
//   - DB 有 UNIQUE (user_id, media_type, media_id) 兜底防重复
//   - 业务焦点是 Toggle / BatchCheck (心形按钮 + 列表卡片)
//
// 跟 history 共享:
//   - user_id 走 metadata
//   - mediaType 白名单 (见下面的 validMediaTypes; 不含音乐)
//   - Service-side enrich (调 media 各 subservice)
//   - Layer 派目录布局
package favorite

import (
	"time"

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

// MediaType 白名单 (跟 history 一致, 业务约定剔除音乐 album / song)。
// 音声 (voice) 收藏的单位是单集 (一个 voice id); ⛔ 不做系列收藏, 也不拿第一集冒充系列。
const (
	MediaTypeAnime    = "anime"
	MediaTypeAV       = "av"
	MediaTypeUraAnime = "ura_anime"
	MediaTypeDrama    = "drama"
	MediaTypeThreed   = "threed"
	MediaTypeClip     = "clip"
	MediaTypeMovie    = "movie"
	MediaTypeVoice    = "voice"
)

var validMediaTypes = map[string]bool{
	MediaTypeAnime:    true,
	MediaTypeAV:       true,
	MediaTypeUraAnime: true,
	MediaTypeDrama:    true,
	MediaTypeThreed:   true,
	MediaTypeClip:     true,
	MediaTypeMovie:    true,
	MediaTypeVoice:    true,
}

// IsValidMediaType 检查 mediaType 是否在白名单。
func IsValidMediaType(mt string) bool {
	return validMediaTypes[mt]
}
