package gormdb

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// paramSentinel 是一个不会出现在任何 SQL 文本里的参数值: 日志里出现它 = 参数值泄漏进了日志。
const paramSentinel = "参数值-7f3a9c"

// findMissingByName 走 GORM 的真实路径发一条带绑定参数、必然出错的查询。
func findMissingByName(ctx context.Context, db *gorm.DB) error {
	var rows []rowModel
	return db.WithContext(ctx).Table("missing_table").Where("name = ?", paramSentinel).Find(&rows).Error
}

// sqlAttr 取一条日志记录里的 sql 属性。
func sqlAttr(t *testing.T, r slog.Record) string {
	t.Helper()
	var sql string
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "sql" {
			sql = a.Value.String()
			return false
		}
		return true
	})
	if sql == "" {
		t.Fatalf("「%s」没有 sql 属性", r.Message)
	}
	return sql
}

// ⭐ 日志里的语句不带参数值 (只留占位符): 参数里有用户输入 (邮箱、搜索词……),
// 而日志会进采集端, 被看日志的人与 AI 读到。
func TestTrace_语句不带参数值(t *testing.T) {
	rec := captureSlog(t)
	db := openFakeDB(t, 0)

	if err := findMissingByName(context.Background(), db); err == nil {
		t.Fatal("假驱动应报错")
	}
	if len(rec.records) != 1 {
		t.Fatalf("应记 1 条, 实际 %d 条", len(rec.records))
	}
	sql := sqlAttr(t, rec.records[0])
	if strings.Contains(sql, paramSentinel) {
		t.Errorf("日志的 sql 带了参数值: %s", sql)
	}
	if !strings.Contains(sql, "?") {
		t.Errorf("日志的 sql 应保留占位符: %s", sql)
	}
}

// 阳性对照: 同一条查询换成不过滤参数的 logger, 参数值必然出现 ——
// 证明上一条测试的「没有」是过滤的结果, 不是装置看不见参数。
func TestTrace_阳性对照_不过滤时参数值可见(t *testing.T) {
	rec := captureSlog(t)
	db := openFakeDB(t, 0)
	db = db.Session(&gorm.Session{Logger: unfilteredLogger{newSlogLogger(logger.Warn, 0)}})

	if err := findMissingByName(context.Background(), db); err == nil {
		t.Fatal("假驱动应报错")
	}
	if len(rec.records) != 1 {
		t.Fatalf("应记 1 条, 实际 %d 条", len(rec.records))
	}
	if sql := sqlAttr(t, rec.records[0]); !strings.Contains(sql, paramSentinel) {
		t.Errorf("不过滤时 sql 应带参数值, 实际: %s", sql)
	}
}

// unfilteredLogger 只转发 logger.Interface 的方法, 不实现 gorm.ParamsFilter。
type unfilteredLogger struct{ inner logger.Interface }

func (l unfilteredLogger) LogMode(level logger.LogLevel) logger.Interface {
	return unfilteredLogger{l.inner.LogMode(level)}
}
func (l unfilteredLogger) Info(ctx context.Context, msg string, args ...any) {
	l.inner.Info(ctx, msg, args...)
}
func (l unfilteredLogger) Warn(ctx context.Context, msg string, args ...any) {
	l.inner.Warn(ctx, msg, args...)
}
func (l unfilteredLogger) Error(ctx context.Context, msg string, args ...any) {
	l.inner.Error(ctx, msg, args...)
}
func (l unfilteredLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.inner.Trace(ctx, begin, fc, err)
}
