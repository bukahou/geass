package shared

import (
	"context"

	"gorm.io/gorm"
)

// YearCount 某个发行年份与这一年的作品数。
type YearCount struct {
	Year  int `gorm:"column:y"`
	Count int `gorm:"column:n"`
}

// ListReleaseYearCounts 按 release_date 的年份统计作品数, 年份升序; release_date 为 NULL 的不计。
//
// anime / movie / drama 三张表的这段 SQL 只差表名, 所以只写一份。
// ⛔ table 会拼进 SQL (GORM 的 Table() 不转义), 只能由各 repository 用常量给出。
//
// ⭐ release_date 是 DATE 列, YEAR() 不受会话时区影响 (不像 TIMESTAMP 列)。
// 年份表达式与组合筛选的「年份之一」共用 (releaseYearExpr): 某年的部数等于按这一年筛的总数。
func ListReleaseYearCounts(ctx context.Context, db *gorm.DB, table string) ([]YearCount, error) {
	var out []YearCount
	err := db.WithContext(ctx).
		Table(table).
		Select(releaseYearExpr + " AS y, COUNT(*) AS n").
		Where("release_date IS NOT NULL").
		Group("y").
		Order("y ASC").
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}
