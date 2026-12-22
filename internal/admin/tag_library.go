package admin

import (
	"context"
	"fmt"
)

// 标签页: 一类作品的整个标签库, 每个标签用在多少作品上、那些作品有没有人看。

// TagUsageRow 一个标签的用量。
type TagUsageRow struct {
	ID    int64
	Name  string
	Works int64
	// WatchedWorks 其中有人看过的作品; WatchRecords 这些作品一共有多少条播放历史
	WatchedWorks int64
	WatchRecords int64
}

// TagLibrary 标签页。
type TagLibrary struct {
	TaggableTypes []string
	Tags          []TagUsageRow
	// InUse 有作品在用的; Unwatched 在用、但下面的作品全都没人看过的
	InUse     int32
	Unwatched int32
}

// ListTagUsage 这一类标签库里的全部标签, 作品多的在前; 没有作品在用的也在 (作品数 0, 自然排在最后)。
func (r *Repository) ListTagUsage(ctx context.Context, t mediaTable) ([]TagUsageRow, error) {
	// 播放历史先按作品合好再接: 直接接会把一部作品的多条历史摊成多行, 作品数就数重了
	q := fmt.Sprintf(`
SELECT t.id, t.name, COUNT(m.id) AS works,
       COALESCE(SUM(h.records > 0),0) AS watched_works, COALESCE(SUM(h.records),0) AS watch_records
FROM tags t
LEFT JOIN %[1]s x ON x.tag_id = t.id
LEFT JOIN %[3]s m ON m.id = x.%[2]s
LEFT JOIN (SELECT media_id, COUNT(*) AS records FROM history WHERE media_type = ? GROUP BY media_id) h ON h.media_id = m.id
WHERE t.tag_type = ?
GROUP BY t.id, t.name
ORDER BY works DESC, watched_works DESC, t.id`, "`"+t.TagTable+"`", "`"+t.TagFK+"`", "`"+t.Table+"`")
	var rows []TagUsageRow
	if err := r.db.WithContext(ctx).Raw(q, t.Type, t.TagType).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 的标签库失败: %w", t.Type, err)
	}
	return rows, nil
}

// FindTag 在这一类的标签库里找一个标签; 没有 → nil。
func (r *Repository) FindTag(ctx context.Context, t mediaTable, id int64) (*TagRow, error) {
	if t.TagType == "" {
		return nil, nil
	}
	var rows []TagRow
	if err := r.db.WithContext(ctx).Raw("SELECT id, name FROM tags WHERE id = ? AND tag_type = ?", id, t.TagType).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// TagLibrary 标签页; 没有标签库的类型报 invalidQueryError。
func (s *WorkService) TagLibrary(ctx context.Context, mediaType string) (TagLibrary, error) {
	t, err := lookupMediaTable(mediaType)
	if err != nil {
		return TagLibrary{}, invalidQueryError("不认识的类型: " + mediaType)
	}
	if t.TagType == "" {
		return TagLibrary{}, invalidQueryError("这一类没有标签")
	}
	tags, err := s.repo.ListTagUsage(ctx, t)
	if err != nil {
		return TagLibrary{}, err
	}
	out := TagLibrary{Tags: tags}
	for _, mt := range mediaTables {
		if mt.TagType != "" {
			out.TaggableTypes = append(out.TaggableTypes, mt.Type)
		}
	}
	for _, tag := range tags {
		if tag.Works == 0 {
			continue
		}
		out.InUse++
		if tag.WatchedWorks == 0 {
			out.Unwatched++
		}
	}
	return out, nil
}
