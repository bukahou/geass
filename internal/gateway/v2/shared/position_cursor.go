package shared

import (
	"encoding/base64"
	"encoding/json"
	"time"
)

// ===== 按「上一页最后一项」翻页的游标 =====
//
// 列表里的项会在翻页途中增减的端点 (片单: 就在这一页上移出) 用它: 游标里装上一页最后一项的排序键,
// 下一页从它后面取, 前面少了几项、多了几项都不影响。
//
// ⭐ 游标里同时留着 offset: 下游还是不认识位置的旧版本, 或这个游标被转到旧版本的网关上时, 照旧按 offset 翻
// (结果与以前一样, ⛔ 不会报错或从头再来)。反过来, 只有 offset 的旧游标也照收, 从下一页起换成带位置的。

// ListPosition 列表里一项的位置: 排序键 (时间) 与它是哪部作品 (同一时刻的几项靠这个分先后)。
type ListPosition struct {
	SortedAt  time.Time
	MediaType string
	MediaID   int64
}

// DecodePositionCursor 取出游标里的位置; 没有游标、旧游标、解不开的都是 nil (由 PageParams 按 offset 处理, 坏游标从头开始)。
// ⚠️ 只看齐不齐, 里面的值合不合法由下游判断 —— 类型与时间的范围是它的规则。
func DecodePositionCursor(cursor *string) *ListPosition {
	if cursor == nil {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(*cursor)
	if err != nil {
		return nil
	}
	var p cursorPayload
	if json.Unmarshal(b, &p) != nil || p.Type == "" || p.ID == 0 {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, p.Key)
	if err != nil {
		return nil
	}
	return &ListPosition{SortedAt: at, MediaType: p.Type, MediaID: p.ID}
}

// NextPositionCursor 下一页的游标: 判据同 NextCursor (本页拿满才有)。
// last 是下游给的这一页最后一项的位置; 下游没给 (旧版本, 或这份列表没有位置) 时退回只带 offset 的游标。
func NextPositionCursor(limit *int, cursor *string, got int, last *ListPosition) string {
	p := cursorPayload{Offset: nextOffset(limit, cursor, got)}
	if last != nil {
		p.Key, p.Type, p.ID = last.SortedAt.UTC().Format(time.RFC3339Nano), last.MediaType, last.MediaID
	}
	return encodeCursor(p)
}
