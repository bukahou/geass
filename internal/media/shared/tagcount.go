package shared

import (
	"context"

	"gorm.io/gorm"
)

// TagCount 一个标签及其在某个媒体类型下的作品数。
type TagCount struct {
	TagID int64 `gorm:"column:tag_id"`
	Count int   `gorm:"column:n"`
}

// ListUsedTagCounts 聚合某个 <类型>_tags 关联表, 返回"每个标签有几部作品"。
//
// # ⭐ 为什么写在 shared 而不是各类型的 repository 里
//
// 七个类型的这段 SQL 【逐字相同】, 只有表名不同 —— 复制七遍就是七处要一起改的地方,
// 而全局约定是"复制 3 次必抽象"。⇒ 表名参数化, 只有一份实现。
//
// # ⚠️ 表名是【调用方给的字符串】, 所以它不能来自请求
//
// 各 repository 用【常量】调它 (anime 传 "anime_tags"), ⛔ 永远不要把它接到
// 任何来自外部输入的值上 —— 那一步就是 SQL 注入。GORM 的 Table() 不转义表名。
//
// # ⚠️ 排序的第二键是稳定性用的
//
// (count DESC, tag_id ASC) —— 只按 count 排的话, 同数标签每次返回的顺序可能不同,
// 而调用方"取前 N"会因此抖动: 用户刷新一下, 片库的分段顺序就变了。
//
// ⭐ 成本: tag_id 在关联表的联合主键里 ⇒ 覆盖索引扫描, 表本身也只有几百行
// (实测各类型 9–67 个标签)。⛔ 不需要缓存。
func ListUsedTagCounts(ctx context.Context, db *gorm.DB, joinTable string, limit int) ([]TagCount, error) {
	q := db.WithContext(ctx).
		Table(joinTable).
		Select("tag_id, COUNT(*) AS n").
		Group("tag_id").
		Order("n DESC, tag_id ASC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	var out []TagCount
	if err := q.Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}
