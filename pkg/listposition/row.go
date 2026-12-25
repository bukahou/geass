// Package listposition 按「上一页最后一项」的位置翻页: 列表里的项在翻页途中会增减、会换位置时,
// 按「跳过前 N 项」取下一页会漏掉或重复同样多的几项; 从上一页最后一项的位置之后取, 前面怎么变都不影响后面。
// 比的是排序键, 不去找那一行: 那一行自己被删了、换了位置, 也照样接得上。
package listposition

import (
	"time"

	"gorm.io/gorm"
)

// Row 一行在「时间倒序, 同一时刻按行 id 倒序」的列表 (收藏、观看历史) 里的位置。
type Row struct {
	At time.Time
	ID int64
}

// Of 给出这一行的位置。没有时间的行 (时间列为 NULL) 排在最后、说不出位置, 为 nil —— 下一页退回按页码取。
func Of(at time.Time, id int64) *Row {
	if at.IsZero() {
		return nil
	}
	return &Row{At: at, ID: id}
}

// Valid 是不是一个可能由列表给出来的位置。位置经客户端手里的游标转回来, 可以被改成任何值。
func (r *Row) Valid() bool { return r.ID > 0 && TimeInRange(r.At) }

// RowsAfter 只留排在这个位置之后的行; r 为 nil 时原样返回。
// ⚠️ 与调用方的 ORDER BY <timeColumn> DESC, id DESC 是同一个排序键, 改一处必须两处一起改。
func (r *Row) RowsAfter(q *gorm.DB, timeColumn string) *gorm.DB {
	if r == nil {
		return q
	}
	return q.Where("("+timeColumn+" < ? OR ("+timeColumn+" = ? AND id < ?) OR "+timeColumn+" IS NULL)", r.At, r.At, r.ID)
}

// TimeInRange 位置里的时间数据库收不收得下。年份离谱的时间驱动会报错, 那是请求的问题, ⛔ 不能变成内部错误。
func TimeInRange(t time.Time) bool {
	year := t.UTC().Year()
	return year >= 1970 && year < 9999
}
