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

// TagImageSource 说明「标签下评分最高那部的配图」去哪张表、取哪一列。
//
// ⛔ 四个字段都会拼进 SQL (表名 / 列名不能走绑定参数), 只能由各 repository 用【常量】给出,
// ⛔ 永远不要接到外部输入上 —— 与 ListUsedTagCounts 的 joinTable 同一条约定。
type TagImageSource struct {
	JoinTable  string // 关联表, 如 "anime_tags"
	MediaTable string // 主表, 如 "anime"
	MediaFK    string // 关联表里指向主表的列, 如 "anime_id"
	// ImageExpr 以主表别名 m 写的取图表达式, 结果是【相对路径】(如 "m.cover_url")。
	ImageExpr string
}

// TagCountImage 一个标签、它的作品数、以及配图。
//
// Image 在仓储层是 DB 里的相对路径, service 用 URLBuilder 拼成完整 URL 后原地替换
// (与各资源 model 的 CoverURL 同一做法); 那部作品没有图时为空串。
type TagCountImage struct {
	TagID int64  `gorm:"column:tag_id"`
	Count int    `gorm:"column:n"`
	Image string `gorm:"column:image_path"`
}

// ListUsedTagCountsWithImage 同 ListUsedTagCounts (计数口径、排序、limit 完全一样),
// 每个标签再带一张配图: 这个标签下评分最高 (同分 id 最大) 那部作品的图。
//
// ⭐ 用窗口函数 ROW_NUMBER() 在一条 SQL 里为每个标签挑出第一名。
// ⛔ 不写「WHERE m.id = (SELECT … ORDER BY rating DESC LIMIT 1)」这种关联子查询:
// TiDB 对关联子查询的求值与 MySQL 不同 (music 的 LatestCoverPaths 注释里记过一次),
// 窗口函数在两边语义一致。
//
// ⚠️ 挑的是【评分最高的那部】, 不是「有图的里评分最高的那部」: 那部没有图时 Image 为空串,
// 调用方省略配图即可。rating 为 NULL 的在 DESC 下排在最后。
func ListUsedTagCountsWithImage(ctx context.Context, db *gorm.DB, src TagImageSource, limit int) ([]TagCountImage, error) {
	counts := db.Table(src.JoinTable).
		Select("tag_id, COUNT(*) AS n").
		Group("tag_id").
		Order("n DESC, tag_id ASC")
	if limit > 0 {
		counts = counts.Limit(limit)
	}
	ranked := db.Table(src.JoinTable + " AS jt").
		Select("jt.tag_id, " + src.ImageExpr + " AS image_path, " +
			"ROW_NUMBER() OVER (PARTITION BY jt.tag_id ORDER BY m.rating DESC, m.id DESC) AS rn").
		Joins("JOIN " + src.MediaTable + " AS m ON m.id = jt." + src.MediaFK)

	var out []TagCountImage
	err := db.WithContext(ctx).
		Table("(?) AS c", counts).
		Select("c.tag_id, c.n, COALESCE(p.image_path, '') AS image_path").
		Joins("LEFT JOIN (?) AS p ON p.tag_id = c.tag_id AND p.rn = 1", ranked).
		Order("c.n DESC, c.tag_id ASC").
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// TagImagesToURLs 把 rows 里的配图相对路径原地拼成完整 URL (与封面同一个 URLBuilder) 并返回 rows。
// 空路径保持空串 —— BuildCoverURL 对空串返回空串。
func TagImagesToURLs(rows []TagCountImage, b *URLBuilder) []TagCountImage {
	for i := range rows {
		rows[i].Image = b.BuildCoverURL(rows[i].Image)
	}
	return rows
}

// TagPickSource 说明「标签下最新那部」去哪张表、按什么排。⛔ 全部拼进 SQL, 只能是常量。
type TagPickSource struct {
	JoinTable  string // 关联表, 如 "av_tags"
	MediaTable string // 主表, 如 "av"
	MediaFK    string // 关联表里指向主表的列, 如 "av_id"
	// OrderExpr 以主表别名 m 写的「新的在前」全序, 如 "m.release_date DESC, m.id DESC"。
	OrderExpr string
}

// TagCountPick 一个标签、它的作品数、以及按 OrderExpr 排在最前的那部作品的 id。
type TagCountPick struct {
	TagID  int64 `gorm:"column:tag_id"`
	Count  int   `gorm:"column:n"`
	PickID int64 `gorm:"column:pick_id"`
}

// ListUsedTagCountsWithPick 同 ListUsedTagCounts (计数口径、排序、limit 完全一样),
// 每个标签再带一部作品的 id: 这个标签下按 OrderExpr 排第一的那部。
//
// ⭐ 只挑 id、不在 SQL 里拼图: 私密类型的配图是「第一张剧照, 没有就封面」, 剧照的路径约定
// 只在各 service 里 (BuildStillURLs 那一处), ⛔ 不在 SQL 里再写一份。调用方拿 id 一次 ListByIDs 取回作品再定图。
// 与 ListUsedTagCountsWithImage 一样用 ROW_NUMBER() (TiDB 与 MySQL 语义一致), ⛔ 不用关联子查询。
func ListUsedTagCountsWithPick(ctx context.Context, db *gorm.DB, src TagPickSource, limit int) ([]TagCountPick, error) {
	counts := db.Table(src.JoinTable).
		Select("tag_id, COUNT(*) AS n").
		Group("tag_id").
		Order("n DESC, tag_id ASC")
	if limit > 0 {
		counts = counts.Limit(limit)
	}
	ranked := db.Table(src.JoinTable + " AS jt").
		Select("jt.tag_id, m.id AS pick_id, " +
			"ROW_NUMBER() OVER (PARTITION BY jt.tag_id ORDER BY " + src.OrderExpr + ") AS rn").
		Joins("JOIN " + src.MediaTable + " AS m ON m.id = jt." + src.MediaFK)

	var out []TagCountPick
	err := db.WithContext(ctx).
		Table("(?) AS c", counts).
		Select("c.tag_id, c.n, COALESCE(p.pick_id, 0) AS pick_id").
		Joins("LEFT JOIN (?) AS p ON p.tag_id = c.tag_id AND p.rn = 1", ranked).
		Order("c.n DESC, c.tag_id ASC").
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// TagPickIDs 取出各标签挑中的作品 id (去掉 0 与重复), 给一次 ListByIDs 用。
func TagPickIDs(rows []TagCountPick) []int64 {
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.PickID == 0 || seen[r.PickID] {
			continue
		}
		seen[r.PickID] = true
		ids = append(ids, r.PickID)
	}
	return ids
}

// TagPicksToImages 把挑中的作品换成配图: imageOf[id] 是那部的配图完整 URL; 取不到为空串。
func TagPicksToImages(rows []TagCountPick, imageOf map[int64]string) []TagCountImage {
	out := make([]TagCountImage, 0, len(rows))
	for _, r := range rows {
		out = append(out, TagCountImage{TagID: r.TagID, Count: r.Count, Image: imageOf[r.PickID]})
	}
	return out
}
