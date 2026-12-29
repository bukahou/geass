package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

// 这组测试连真库 (GEASS_TEST_DB_DSN, 见 internal/testdb): 要验的是 DELETE ... LIMIT
// 的分批与各条件在数据库里的实际效果。表名带 test_ 前缀, 用后即删。

func createTestTable(t *testing.T, db *gorm.DB, table, cols string) {
	t.Helper()
	db.Exec("DROP TABLE IF EXISTS " + table)
	if err := db.Exec(fmt.Sprintf("CREATE TABLE %s (id BIGINT PRIMARY KEY AUTO_INCREMENT, %s) DEFAULT CHARSET=utf8mb4", table, cols)).Error; err != nil {
		t.Fatalf("建表 %s 失败: %v", table, err)
	}
	t.Cleanup(func() { db.Exec("DROP TABLE IF EXISTS " + table) })
}

func countRows(t *testing.T, db *gorm.DB, table, where string, args ...any) int64 {
	t.Helper()
	var n int64
	q := "SELECT COUNT(*) FROM " + table
	if where != "" {
		q += " WHERE " + where
	}
	if err := db.Raw(q, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// 会话: 失效且久未活动的、过期很久的删掉; 有效的、刚失效的、刚过期的留下。
func TestSessionRetention(t *testing.T) {
	db := openTestDB(t)
	const table = "test_sessions_retention"
	createTestTable(t, db, table, "tag VARCHAR(32) NOT NULL, is_valid TINYINT(1) NOT NULL, last_active_at DATETIME NOT NULL, expires_at DATETIME NOT NULL")
	now := time.Now()
	old, recent, future := now.Add(-40*24*time.Hour), now.Add(-time.Hour), now.Add(10*24*time.Hour)
	rows := []struct {
		tag          string
		valid        bool
		active, exps time.Time
	}{
		{"valid-active", true, recent, future},                    // 留
		{"invalid-recent", false, recent, future},                 // 留: 刚失效
		{"invalid-old", false, old, future},                       // 删: 失效且 40 天没活动
		{"expired-old", true, old, now.Add(-35 * 24 * time.Hour)}, // 删: 过期 35 天
		{"expired-recent", true, recent, now.Add(-time.Hour)},     // 留: 刚过期
	}
	for _, r := range rows {
		if err := db.Exec("INSERT INTO "+table+" (tag, is_valid, last_active_at, expires_at) VALUES (?, ?, ?, ?)", r.tag, r.valid, r.active, r.exps).Error; err != nil {
			t.Fatal(err)
		}
	}
	n, err := SessionRetention(table).Purge(context.Background(), db, now.Add(-30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("应删 2 行, 实际 %d", n)
	}
	for _, gone := range []string{"invalid-old", "expired-old"} {
		if countRows(t, db, table, "tag = ?", gone) != 0 {
			t.Errorf("%s 应已删除", gone)
		}
	}
	if countRows(t, db, table, "") != 3 {
		t.Errorf("应留下 3 行")
	}
}

// 验证码与登录历史: 早于 cutoff 的删掉; 失败计数沿用同一套分批删除。
func TestVerificationLoginFailureRetention(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now()
	cutoff := now.Add(-30 * 24 * time.Hour)

	createTestTable(t, db, "test_verif_retention", "expires_at DATETIME NOT NULL")
	db.Exec("INSERT INTO test_verif_retention (expires_at) VALUES (?), (?)", now.Add(-31*24*time.Hour), now.Add(-29*24*time.Hour))
	if n, err := VerificationRetention("test_verif_retention").Purge(ctx, db, cutoff); err != nil || n != 1 {
		t.Fatalf("验证码应删 1 行, 实际 %d (%v)", n, err)
	}

	createTestTable(t, db, "test_logins_retention", "login_time DATETIME NOT NULL")
	db.Exec("INSERT INTO test_logins_retention (login_time) VALUES (?), (?)", now.Add(-200*24*time.Hour), now.Add(-100*24*time.Hour))
	if n, err := LoginRetention("test_logins_retention").Purge(ctx, db, now.Add(-180*24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("登录历史应删 1 行, 实际 %d (%v)", n, err)
	}

	createTestTable(t, db, "test_mail_retention", "sent_at DATETIME NOT NULL")
	db.Exec("INSERT INTO test_mail_retention (sent_at) VALUES (?), (?)", now.Add(-31*24*time.Hour), now.Add(-29*24*time.Hour))
	if n, err := MailDeliveryRetention("test_mail_retention").Purge(ctx, db, cutoff); err != nil || n != 1 {
		t.Fatalf("寄信记录应删 1 行, 实际 %d (%v)", n, err)
	}

	createTestTable(t, db, "test_failures_retention", "last_fail_at DATETIME NOT NULL")
	db.Exec("INSERT INTO test_failures_retention (last_fail_at) VALUES (?), (?)", now.Add(-31*24*time.Hour), now)
	if n, err := FailureRetention("test_failures_retention").Purge(ctx, db, cutoff); err != nil || n != 1 {
		t.Fatalf("失败计数应删 1 行, 实际 %d (%v)", n, err)
	}
}

// 超过一批的行要分多批删干净 (每批 purgeBatch 行)。
func TestRetention_分批删干净(t *testing.T) {
	db := openTestDB(t)
	const table = "test_batch_retention"
	createTestTable(t, db, table, "login_time DATETIME NOT NULL")
	total := purgeBatch*2 + 37
	old := time.Now().Add(-365 * 24 * time.Hour).Format("2006-01-02 15:04:05")
	vals := make([]string, 0, total)
	for range total {
		vals = append(vals, "('"+old+"')")
	}
	if err := db.Exec("INSERT INTO " + table + " (login_time) VALUES " + strings.Join(vals, ",")).Error; err != nil {
		t.Fatal(err)
	}
	n, err := LoginRetention(table).Purge(context.Background(), db, time.Now().Add(-180*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(total) || countRows(t, db, table, "") != 0 {
		t.Fatalf("应分批删光 %d 行, 实际删了 %d, 剩 %d", total, n, countRows(t, db, table, ""))
	}
}
