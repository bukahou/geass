package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

const (
	workEditLimit      = 500 // 一次最多改多少部; 随作品页下发
	workEditAction     = "work.edit"
	workBulkEditAction = "work.bulk_edit"
)

// WorkEditService 改作品的资料与标签: 单部在这里, 批量在 work_bulk_edit.go, 能改哪些字段在 work_field.go。
type WorkEditService struct {
	repo  *Repository
	works *WorkService
	cache mediaCacheRefresher
	now   func() time.Time
}

// mediaCacheRefresher 改完以后清掉主站这一类的查询缓存。返回 0 = 主站马上看得到; 大于 0 = 没清掉, 最多要过这么久才更新。
type mediaCacheRefresher interface {
	RefreshMediaCache(ctx context.Context, t mediaTable) (staleFor time.Duration)
}

// NewWorkEditService 构造; works 用来取表单头部那一行。
func NewWorkEditService(repo *Repository, works *WorkService, cache mediaCacheRefresher) *WorkEditService {
	return &WorkEditService{repo: repo, works: works, cache: cache, now: time.Now}
}

// FieldChange 改一个字段: From 是改的人看到的原值。
type FieldChange struct{ Key, From, To string }

// WorkEdit 对一部作品的一次改动。
type WorkEdit struct {
	Changes             []FieldChange
	AddTags, RemoveTags []int64
}

// SaveOutcome 保存的结果。
type SaveOutcome struct {
	Changed, Unchanged int32
	// StaleFor 见 mediaCacheRefresher
	StaleFor time.Duration
}

// fieldConflict 一个被别人改过的字段与它现在的值。
type fieldConflict struct {
	Field   workField
	Current string
}

// editConflictError 看到的与库里现在的不同, 什么都没存。文案直接给用户看。
type editConflictError struct {
	Items   []fieldConflict
	Message string
}

func (e editConflictError) Error() string { return e.Message }

func newFieldConflict(items []fieldConflict) editConflictError {
	var labels []string
	for _, it := range items {
		labels = append(labels, it.Field.Label)
	}
	return editConflictError{Items: items, Message: fmt.Sprintf("有 %d 项刚被改过：%s", len(items), strings.Join(labels, "、"))}
}

// nameTakenError 撞上了不许重复的名字。文案直接给用户看。
type nameTakenError string

func (e nameTakenError) Error() string { return string(e) }

// parsedChange 整理、校验过的一项改动。
type parsedChange struct {
	field    workField
	from, to string
}

func editableTable(mediaType string) (mediaTable, error) {
	t, err := lookupMediaTable(mediaType)
	if err != nil {
		return mediaTable{}, invalidQueryError("不认识的类型: " + mediaType)
	}
	return t, nil
}

// editableField 能改的字段; 其余的 (不认识的、认作品用的列、封面) 一律拒绝。
func editableField(t mediaTable, key string) (workField, error) {
	f, ok := t.field(key)
	if !ok {
		return workField{}, invalidQueryError("这一项不能在这里改: " + key)
	}
	return f, nil
}

func parseChanges(t mediaTable, changes []FieldChange) ([]parsedChange, error) {
	var out []parsedChange
	for _, c := range changes {
		f, err := editableField(t, c.Key)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(p parsedChange) bool { return p.field.Key == c.Key }) {
			return nil, invalidQueryError(f.Label + "写了两遍")
		}
		to, err := f.normalize(c.To)
		if err != nil {
			return nil, err
		}
		out = append(out, parsedChange{field: f, from: c.From, to: to})
	}
	return out, nil
}

// Save 改一部作品, 在一个事务里, 有一项不成立就一项都不存。
// 写错了报 invalidQueryError, 不在片库报 ErrWorkNotFound, 有字段被别人改过报 editConflictError, 撞名报 nameTakenError。
func (s *WorkEditService) Save(ctx context.Context, actor binuuid.ID, ref workRef, edit WorkEdit) (SaveOutcome, error) {
	t, err := editableTable(ref.MediaType)
	if err != nil {
		return SaveOutcome{}, err
	}
	changes, err := parseChanges(t, edit.Changes)
	if err != nil {
		return SaveOutcome{}, err
	}
	tags, err := s.parseTagEdit(ctx, t, edit.AddTags, edit.RemoveTags)
	if err != nil {
		return SaveOutcome{}, err
	}
	if len(changes) == 0 && tags.empty() {
		return SaveOutcome{}, invalidQueryError("没有要改的")
	}
	fields := make([]workField, len(changes))
	for i, c := range changes {
		fields[i] = c.field
	}
	batch, err := s.repo.runOperation(ctx, actor, workEditAction, func(tx *Repository, batch *operationBatch) error {
		values, err := tx.loadFieldValues(ctx, t, []int64{ref.ID}, fields, true)
		if err != nil {
			return err
		}
		current, ok := values[ref.ID]
		if !ok {
			return ErrWorkNotFound
		}
		batch.At = s.now()
		diff := newWorkDiff()
		columns, err := diffFields(changes, current, diff)
		if err != nil {
			return err
		}
		if len(columns) > 0 {
			if err := tx.updateWorkColumns(ctx, t, []int64{ref.ID}, columns); err != nil {
				return explainDuplicate(err, changes)
			}
		}
		if err := tx.applyTagEdit(ctx, t, tags, []int64{ref.ID}, map[int64]*workDiff{ref.ID: diff}); err != nil {
			return err
		}
		batch.addWork(ref, diff)
		return nil
	})
	if err != nil {
		return SaveOutcome{}, err
	}
	return s.finish(ctx, t, batch, 1), nil
}

// diffFields 与库里现在的值比: 要写哪几列。已经是要改成的值就不动; 与改的人看到的不同就报 editConflictError。
func diffFields(changes []parsedChange, current []string, diff *workDiff) ([]columnValue, error) {
	var (
		columns   []columnValue
		conflicts []fieldConflict
	)
	for i, c := range changes {
		switch current[i] {
		case c.to:
		case c.from:
			columns = append(columns, c.field.columns(c.to)...)
			diff.set(c.field.Key, current[i], c.to)
		default:
			conflicts = append(conflicts, fieldConflict{Field: c.field, Current: current[i]})
		}
	}
	if len(conflicts) > 0 {
		return nil, newFieldConflict(conflicts)
	}
	return columns, nil
}

// explainDuplicate 撞上唯一键时说清撞的是什么。
func explainDuplicate(err error, changes []parsedChange) error {
	if !errors.Is(err, gorm.ErrDuplicatedKey) {
		return err
	}
	for _, c := range changes {
		if c.field.Taken != "" {
			return nameTakenError(c.field.Taken + "：" + c.to)
		}
	}
	return err
}

// finish 存完以后: 有改动就清主站这一类的缓存, 并留一条日志 (只写编号, 不写标题)。
func (s *WorkEditService) finish(ctx context.Context, t mediaTable, batch operationBatch, total int) SaveOutcome {
	changed := len(batch.Targets)
	out := SaveOutcome{Changed: int32(changed), Unchanged: int32(total - changed)}
	if changed > 0 {
		out.StaleFor = s.cache.RefreshMediaCache(ctx, t)
	}
	slog.InfoContext(ctx, "作品资料已保存", "operation_id", batch.ID, "action", batch.Action, "media_type", t.Type,
		"changed", changed, "unchanged", out.Unchanged, "stale_for", out.StaleFor)
	return out
}

// workDiff 一部作品改到的部分, 写进操作记录。
type workDiff struct{ before, after map[string]any }

func newWorkDiff() *workDiff { return &workDiff{before: map[string]any{}, after: map[string]any{}} }

func (d *workDiff) set(key string, before, after any) { d.before[key], d.after[key] = before, after }

// addWork 改到了才记。
func (b *operationBatch) addWork(ref workRef, d *workDiff) {
	if len(d.after) > 0 {
		b.Targets = append(b.Targets, operationTarget{Type: ref.MediaType, ID: fmt.Sprint(ref.ID), Before: d.before, After: d.after})
	}
}
