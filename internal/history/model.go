// Package history 实现用户播放历史的三层架构。
//
// 跟其他服务的核心差异:
//   - 跨服务调用 (调 media 各 subservice 拼装 mediaInfo, 见 internal/mediaclient)
//   - user_id 从 gRPC metadata 取, 不在请求体
//   - mediaType 白名单 (剔除音乐)
//   - 单文件 service (Layer 派), 跟 anime 同款
package history

import (
	"time"

	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
)

// History 对应 DB 表 geass_v2.history。
//
// 字段废弃: progress / duration (老字段, GORM 不映射, INSERT 走 DB default 0)。
type History struct {
	ID              int64      `gorm:"column:id;primaryKey"`
	UserID          binuuid.ID `gorm:"column:user_id"`
	MediaType       string     `gorm:"column:media_type"`
	MediaID         int64      `gorm:"column:media_id"`
	Episode         int32      `gorm:"column:episode"`
	WatchDuration   int32      `gorm:"column:watch_duration"`
	TotalDuration   int32      `gorm:"column:total_duration"`
	ProgressPercent float64    `gorm:"column:progress_percent"`
	IsCompleted     bool       `gorm:"column:is_completed"`
	PlayedAt        time.Time  `gorm:"column:played_at;autoCreateTime"`
}

// TableName 显式指定 DB 表名 (跟 Java 表名一致, 单数 history)。
func (History) TableName() string { return "history" }

// validMediaTypes 会记观看历史的类型。
// 音声 (voice) 每集一条: 一个 voice id 就是一部作品, 集号按单集资源的约定记 1。
//
//mediatype:except album song -- 音乐没有观看历史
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

// IsValidMediaType 检查 mediaType 是否在白名单 (空字符串视为无效, 单独走 List 全部分支)。
func IsValidMediaType(mt string) bool {
	return validMediaTypes[mt]
}

// ListFilter 是历史列表的过滤条件。
type ListFilter struct {
	// MediaTypes 为空 = 全部类型, 否则 IN 过滤。
	MediaTypes []string
	// UnfinishedOnly 只要最近播放的那一集还没看完的作品。
	UnfinishedOnly bool
}

// IsCompletedThreshold 进度阈值 (>=90% 视为完成播放)。
const IsCompletedThreshold = 90.0

// maxProgressPercent history.progress_percent (decimal(5,2)) 放得下的最大值。
// 位置越过时长时百分比会大于 100; 时长报小了能大到这一列放不下, 整条写入就会失败。
const maxProgressPercent = 999.99

// RemainingSeconds 这一集还剩几秒 = 时长 − 看到的位置 (不小于 0)。
// 时长未知 (≤ 0) 时 ok = false: 剩余时长算不出来, 调用方省略这一项, ⛔ 不按 0 填。
func (h *History) RemainingSeconds() (seconds int32, ok bool) {
	if h.TotalDuration <= 0 {
		return 0, false
	}
	// 上报的位置可能越过时长 (客户端取到的时长偏短), 剩余按 0 计
	return max(h.TotalDuration-h.WatchDuration, 0), true
}
