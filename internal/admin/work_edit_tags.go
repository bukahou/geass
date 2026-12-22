package admin

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// 改资料时的标签: 只能从这一类自己的标签库里选 (tags.tag_type), 不建新的。

const tagInsertChunk = 1000 // 一条语句最多插多少行

// tagEdit 要加的与要去掉的标签; names 是这一类标签库里每个标签的名字。
type tagEdit struct {
	add, remove []int64
	names       map[int64]string
}

func (e tagEdit) empty() bool { return len(e.add) == 0 && len(e.remove) == 0 }

// parseTagEdit 核对标签都在这一类的标签库里。
func (s *WorkEditService) parseTagEdit(ctx context.Context, t mediaTable, add, remove []int64) (tagEdit, error) {
	e := tagEdit{add: sortedIDs(add), remove: sortedIDs(remove)}
	if e.empty() {
		return e, nil
	}
	if t.TagType == "" {
		return tagEdit{}, invalidQueryError("这一类没有标签")
	}
	names, err := s.repo.loadTagNames(ctx, t)
	if err != nil {
		return tagEdit{}, err
	}
	e.names = names
	for _, id := range slices.Concat(e.add, e.remove) {
		name, ok := names[id]
		if !ok {
			return tagEdit{}, invalidQueryError(fmt.Sprintf("这一类的标签库里没有这个标签: %d", id))
		}
		if slices.Contains(e.add, id) && slices.Contains(e.remove, id) {
			return tagEdit{}, invalidQueryError("同一个标签不能又加又去: " + name)
		}
	}
	return e, nil
}

func sortedIDs(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// loggedTag 操作记录里的一个标签。
type loggedTag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (e tagEdit) logged(ids []int64) []loggedTag {
	out := make([]loggedTag, 0, len(ids))
	for _, id := range ids {
		out = append(out, loggedTag{ID: id, Name: e.names[id]})
	}
	return out
}

// applyTagEdit 在事务里给这些作品加、去标签, 改到的记进 diffs。已经有的不重复加, 本来没有的不算去掉。
// ⚠️ 先锁住作品那一行再调用: 两个人同时改同一部的标签时, 后一个要看到前一个改完的样子。
func (r *Repository) applyTagEdit(ctx context.Context, t mediaTable, e tagEdit, ids []int64, diffs map[int64]*workDiff) error {
	if e.empty() {
		return nil
	}
	current, err := r.loadTagIDs(ctx, t, ids, true)
	if err != nil {
		return err
	}
	var (
		added   [][2]int64 // 作品、标签
		dropped []int64
	)
	for _, id := range ids {
		before := current[id]
		after := slices.DeleteFunc(slices.Clone(before), func(tag int64) bool { return slices.Contains(e.remove, tag) })
		if len(after) < len(before) {
			dropped = append(dropped, id)
		}
		for _, tag := range e.add {
			if !slices.Contains(before, tag) {
				added = append(added, [2]int64{id, tag})
				after = append(after, tag)
			}
		}
		if slices.Sort(after); !slices.Equal(before, after) {
			diffs[id].set("tags", e.logged(before), e.logged(after))
		}
	}
	if len(dropped) > 0 {
		q := fmt.Sprintf("DELETE FROM `%s` WHERE `%s` IN ? AND tag_id IN ?", t.TagTable, t.TagFK)
		if err := r.db.WithContext(ctx).Exec(q, dropped, e.remove).Error; err != nil {
			return fmt.Errorf("去掉 %s 的标签失败: %w", t.Type, err)
		}
	}
	for chunk := range slices.Chunk(added, tagInsertChunk) {
		args := make([]any, 0, 2*len(chunk))
		for _, pair := range chunk {
			args = append(args, pair[0], pair[1])
		}
		q := fmt.Sprintf("INSERT INTO `%s` (`%s`, tag_id) VALUES ", t.TagTable, t.TagFK) + strings.TrimSuffix(strings.Repeat("(?,?),", len(chunk)), ",")
		if err := r.db.WithContext(ctx).Exec(q, args...).Error; err != nil {
			return fmt.Errorf("加上 %s 的标签失败: %w", t.Type, err)
		}
	}
	return nil
}

func (r *Repository) loadTagNames(ctx context.Context, t mediaTable) (map[int64]string, error) {
	var rows []TagRow
	if err := r.db.WithContext(ctx).Raw("SELECT id, name FROM tags WHERE tag_type = ?", t.TagType).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 的标签库失败: %w", t.Type, err)
	}
	out := make(map[int64]string, len(rows))
	for _, row := range rows {
		out[row.ID] = row.Name
	}
	return out, nil
}

// loadTagIDs 这些作品现在的标签, 按编号从小到大。lock 只在事务里用: 读到的是已提交的最新值, 并锁住这些行。
func (r *Repository) loadTagIDs(ctx context.Context, t mediaTable, ids []int64, lock bool) (map[int64][]int64, error) {
	var rows []struct{ WorkID, TagID int64 }
	q := fmt.Sprintf("SELECT `%[1]s` AS work_id, tag_id FROM `%[2]s` WHERE `%[1]s` IN ? ORDER BY `%[1]s`, tag_id", t.TagFK, t.TagTable) + lockClause(lock)
	if err := r.db.WithContext(ctx).Raw(q, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 的标签失败: %w", t.Type, err)
	}
	out := map[int64][]int64{}
	for _, row := range rows {
		out[row.WorkID] = append(out[row.WorkID], row.TagID)
	}
	return out, nil
}

// EditTagRow 标签库里可以选的一个标签: 用在多少作品上, 其中这次要改的有几部。
type EditTagRow struct {
	ID       int64
	Name     string
	Works    int64
	Selected int64
}

// listEditTags 这一类的整个标签库, 用得多的在前; 没有作品在用的也在。没有标签库的类型给 nil。
func (r *Repository) listEditTags(ctx context.Context, t mediaTable, selected []int64) ([]EditTagRow, error) {
	if t.TagType == "" {
		return nil, nil
	}
	q := fmt.Sprintf(`
SELECT t.id, t.name, COUNT(x.tag_id) AS works, COALESCE(SUM(x.%[1]s IN ?),0) AS selected
FROM tags t LEFT JOIN %[2]s x ON x.tag_id = t.id
WHERE t.tag_type = ? GROUP BY t.id, t.name ORDER BY works DESC, t.id`, "`"+t.TagFK+"`", "`"+t.TagTable+"`")
	var rows []EditTagRow
	if err := r.db.WithContext(ctx).Raw(q, selected, t.TagType).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 的标签库失败: %w", t.Type, err)
	}
	return rows, nil
}
