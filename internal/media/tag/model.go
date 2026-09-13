// Package tag 实现标签字典服务。
//
// 业务定位: 5 大资源 (anime / drama / av / uraanime, album 不参与) 共享的标签字典。
// 跟其他资源的核心差异:
//   - 无主表 + 子表的层级结构, tag 自己就是被引用的实体
//   - 无 URL 拼接 (不需要 urlBuilder)
//   - 无统计字段 (没有 play/view/favorite count)
//   - 关联表 (xxx_tags) 在各资源 repository 里查, tag service 不持有关联
//
// 数据特征:
//   - 全量 ~99 条 (anime=32 / drama=23 / av=24 / lifan=20)
//   - 几乎不变 (运营手动维护)
//   - 浏览器缓存友好, 前端启动时拉一次字典
package tag

import "time"

// Tag 对应 DB 表 geass_v2.tags。
//
// tag_type 取值: "anime" / "drama" / "av" / "lifan"
// (lifan 是 uraanime 的历史命名, 跟 Java 对齐保留)。
type Tag struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	Name      string    `gorm:"column:name"`
	TagType   string    `gorm:"column:tag_type"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`

	// DmmGenreID FANZA ジャンル 官方 id。目前只有 lifan 类有值, 其余为 NULL(读出为空串)。
	// 2026-09-13 随 lifan 标签体系改用官方 id 匹配而新增, 暂未对外暴露。
	DmmGenreID string `gorm:"column:dmm_genre_id"`
}

// TableName 显式指定 DB 表名 (复数 tags)。Go 包名 tag (单数)。
func (Tag) TableName() string { return "tags" }
