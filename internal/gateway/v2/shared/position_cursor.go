package shared

import (
	"encoding/base64"
	"encoding/json"
	"time"
)

// ===== 按「上一页最后一项」翻页的游标 =====
//
// 列表里的项会在翻页途中增减、换位置的端点 (片单、在追、收藏、观看历史) 用它: 游标里装上一页最后一项的排序键,
// 下一页从它后面取, 前面少了几项、多了几项都不影响。
//
// 位置有两种, 看下游的列表靠什么给同一时刻的几项分先后: 靠哪部作品 (ListPosition) 或靠哪条记录 (RowPosition)。
//
// ⭐ 游标里同时留着 offset: 下游还是不认识位置的旧版本, 或这个游标被转到旧版本的网关上时, 照旧按 offset 翻
// (结果与以前一样, ⛔ 不会报错或从头再来)。反过来, 只有 offset 的旧游标也照收, 从下一页起换成带位置的。

// ListPosition 列表里一项的位置: 排序键 (时间) 与它是哪部作品 (同一时刻的几项靠这个分先后)。
type ListPosition struct {
	SortedAt  time.Time
	MediaType string
	MediaID   int64
}

// RowPosition 列表里一项的位置: 排序键 (时间) 与它是哪条记录 (同一时刻的几项靠这个分先后)。
type RowPosition struct {
	SortedAt time.Time
	RowID    int64
}

// DecodePositionCursor 取出游标里的位置; 没有游标、旧游标、解不开的、装的是另一种位置的都是 nil
// (由 PageParams 按 offset 处理, 坏游标从头开始)。
// ⚠️ 只看齐不齐, 里面的值合不合法由下游判断 —— 类型与时间的范围是它的规则。
func DecodePositionCursor(cursor *string) *ListPosition {
	p, at, ok := decodeSortedAt(cursor)
	if !ok || p.Type == "" || p.ID == 0 {
		return nil
	}
	return &ListPosition{SortedAt: at, MediaType: p.Type, MediaID: p.ID}
}

// DecodeRowCursor 同 DecodePositionCursor, 取靠记录分先后的那种位置。
func DecodeRowCursor(cursor *string) *RowPosition {
	p, at, ok := decodeSortedAt(cursor)
	if !ok || p.Row == 0 {
		return nil
	}
	return &RowPosition{SortedAt: at, RowID: p.Row}
}

// decodeSortedAt 解开游标并取出排序键的时间; 没有、解不开或不是时间时 ok=false。
func decodeSortedAt(cursor *string) (p cursorPayload, at time.Time, ok bool) {
	if cursor == nil {
		return p, at, false
	}
	b, err := base64.RawURLEncoding.DecodeString(*cursor)
	if err != nil || json.Unmarshal(b, &p) != nil {
		return p, at, false
	}
	at, err = time.Parse(time.RFC3339Nano, p.Key)
	return p, at, err == nil
}

// NextPositionCursor 下一页的游标: 判据同 NextCursor (本页拿满才有)。
// last 是下游给的这一页最后一项的位置; 下游没给 (旧版本, 或这份列表没有位置) 时退回只带 offset 的游标。
func NextPositionCursor(limit *int, cursor *string, got int, last *ListPosition) string {
	p := cursorPayload{Offset: nextOffset(limit, cursor, got)}
	if last != nil {
		p.Key, p.Type, p.ID = sortedAtKey(last.SortedAt), last.MediaType, last.MediaID
	}
	return encodeCursor(p)
}

// NextRowCursor 同 NextPositionCursor, 装靠记录分先后的那种位置。
func NextRowCursor(limit *int, cursor *string, got int, last *RowPosition) string {
	p := cursorPayload{Offset: nextOffset(limit, cursor, got)}
	if last != nil {
		p.Key, p.Row = sortedAtKey(last.SortedAt), last.RowID
	}
	return encodeCursor(p)
}

func sortedAtKey(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }
