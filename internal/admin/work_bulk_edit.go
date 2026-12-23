package admin

import (
	"context"
	"fmt"

	"github.com/bukahou/geass/pkg/binuuid"
)

// FieldFill 给一批作品填同一个字段。Overwrite 为 false 时只填空着的;
// 为 true 时 Filled 是改的人看到的「已经填了几部」, 与库里现在的不同就要重新确认。
type FieldFill struct {
	Key, Value string
	Overwrite  bool
	Filled     int32
}

// BulkEdit 对一批同类作品的一次改动。
type BulkEdit struct {
	AddTags, RemoveTags []int64
	Fill                *FieldFill
}

// fillLimit 一次最多给多少部填字段。
func (t mediaTable) fillLimit() int {
	if t.BulkFillLimit > 0 {
		return t.BulkFillLimit
	}
	return workEditLimit
}

func parseFill(t mediaTable, fill *FieldFill) (field workField, value string, err error) {
	if field, err = editableField(t, fill.Key); err != nil {
		return workField{}, "", err
	}
	if field.OneByOne {
		return workField{}, "", invalidQueryError(field.Label + "每部都不一样，不能批量填")
	}
	optional := field
	optional.Required = false // 空的由下面说清, 不说「不能空着」
	if value, err = optional.normalize(fill.Value); err != nil {
		return workField{}, "", err
	}
	if value == "" {
		return workField{}, "", invalidQueryError("没有写" + field.Label + "要填什么")
	}
	return field, value, nil
}

// parseBulkIDs 去重并按编号排好; 一部没有或超过上限报 invalidQueryError。
func parseBulkIDs(ids []int64) ([]int64, error) {
	out := sortedIDs(ids)
	if len(out) == 0 {
		return nil, invalidQueryError("没有选作品")
	}
	if len(out) > workEditLimit {
		return nil, invalidQueryError(fmt.Sprintf("一次最多改 %d 部，这次是 %d 部", workEditLimit, len(out)))
	}
	return out, nil
}

// absentWorks 点名不在片库的; 都在时是空串。
func absentWorks(t mediaTable, ids []int64, values map[int64][]string) string {
	var refused []string
	for _, id := range ids {
		if _, ok := values[id]; !ok {
			refused = append(refused, workRef{MediaType: t.Type, ID: id}.String()+" 不在片库里")
		}
	}
	return nameRefused(refused)
}

// SaveAll 给同一类的一批作品加标签、去标签、填一个字段, 在一个事务里。
// 有一部不在片库、标签或字段不成立就整批不改, 报 invalidQueryError 并点名; 要盖掉的比看到的多 (或少) 报 editConflictError。
func (s *WorkEditService) SaveAll(ctx context.Context, actor binuuid.ID, mediaType string, ids []int64, edit BulkEdit) (SaveOutcome, error) {
	t, err := editableTable(mediaType)
	if err != nil {
		return SaveOutcome{}, err
	}
	if ids, err = parseBulkIDs(ids); err != nil {
		return SaveOutcome{}, err
	}
	var (
		fields []workField
		value  string
	)
	if edit.Fill != nil {
		field, v, err := parseFill(t, edit.Fill)
		if err != nil {
			return SaveOutcome{}, err
		}
		if len(ids) > t.fillLimit() {
			return SaveOutcome{}, invalidQueryError(fmt.Sprintf("这一类一次最多给 %d 部填字段，这次是 %d 部", t.fillLimit(), len(ids)))
		}
		fields, value = []workField{field}, v
	}
	tags, err := s.parseTagEdit(ctx, t, edit.AddTags, edit.RemoveTags)
	if err != nil {
		return SaveOutcome{}, err
	}
	if edit.Fill == nil && tags.empty() {
		return SaveOutcome{}, invalidQueryError("没有要改的")
	}
	batch, err := s.repo.runOperation(ctx, actor, workBulkEditAction, func(tx *Repository, batch *operationBatch) error {
		values, err := tx.loadFieldValues(ctx, t, ids, fields, true)
		if err != nil {
			return err
		}
		if absent := absentWorks(t, ids, values); absent != "" {
			return invalidQueryError("一部都没有改：" + absent)
		}
		batch.At = s.now()
		diffs := make(map[int64]*workDiff, len(ids))
		for _, id := range ids {
			diffs[id] = newWorkDiff()
		}
		if edit.Fill != nil {
			if err := tx.applyFill(ctx, t, *edit.Fill, fields[0], value, ids, values, diffs); err != nil {
				return err
			}
		}
		if err := tx.applyTagEdit(ctx, t, tags, ids, diffs); err != nil {
			return err
		}
		for _, id := range ids {
			addWork(batch, workRef{MediaType: t.Type, ID: id}, diffs[id])
		}
		return nil
	})
	if err != nil {
		return SaveOutcome{}, err
	}
	return s.finish(ctx, t, batch, len(ids)), nil
}

// applyFill 在事务里填一个字段; current 是锁住之后读到的值。
func (r *Repository) applyFill(ctx context.Context, t mediaTable, fill FieldFill, field workField, value string, ids []int64, current map[int64][]string, diffs map[int64]*workDiff) error {
	var (
		filled int32
		write  []int64
	)
	for _, id := range ids {
		old := current[id][0]
		if old != "" {
			filled++
		}
		if old == value || old != "" && !fill.Overwrite {
			continue
		}
		write = append(write, id)
		diffs[id].set(field.Key, old, value)
	}
	if fill.Overwrite && filled != fill.Filled {
		return editConflictError{Message: fmt.Sprintf("这期间有人改过：现在有 %d 部已经填了%s（刚才是 %d 部），请再确认一次", filled, field.Label, fill.Filled)}
	}
	if len(write) == 0 {
		return nil
	}
	return r.updateWorkColumns(ctx, t, write, field.columns(value))
}
