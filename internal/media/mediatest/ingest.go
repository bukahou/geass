package mediatest

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

// InsertLikeIngestScript 按入库脚本的会话写一行: 会话时区 = UTC (TiDB 的系统时区, 脚本的 mysql 会话不设),
// created_at 不给 (走 DEFAULT CURRENT_TIMESTAMP)。写完把这条连接的会话时区还原, 再放回连接池。
// ⛔ sql 只能是常量 (原样执行)。
func InsertLikeIngestScript(t *testing.T, db *gorm.DB, sql string) {
	t.Helper()
	err := db.Connection(func(tx *gorm.DB) error {
		var prev string
		if err := tx.Raw("SELECT @@session.time_zone").Scan(&prev).Error; err != nil {
			return err
		}
		if err := tx.Exec("SET time_zone = '+00:00'").Error; err != nil {
			return err
		}
		insertErr := tx.Exec(sql).Error
		if err := tx.Exec("SET time_zone = ?", prev).Error; err != nil {
			return err
		}
		return insertErr
	})
	if err != nil {
		t.Fatalf("按入库脚本的会话写入失败: %v", err)
	}
}

// CheckWrittenJustNow 读回来的入库时刻应是刚才写入的那一刻 (与现在相差不到 2 分钟);
// 差出整 9 小时 = 墙上时间按错了时区解释。
func CheckWrittenJustNow(t *testing.T, what string, ts *timestamppb.Timestamp) {
	t.Helper()
	if ts == nil {
		t.Fatalf("%s: 没有入库时刻", what)
	}
	if d := time.Since(ts.AsTime()); d < -2*time.Minute || d > 2*time.Minute {
		t.Fatalf("%s: 入库时刻 %s 与现在差 %s, 应是刚写入的那一刻", what, ts.AsTime().Format(time.RFC3339), d.Round(time.Minute))
	}
}
