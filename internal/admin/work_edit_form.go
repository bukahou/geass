package admin

import (
	"context"
	"slices"
)

const bulkSampleCount = 3 // 批量表单的头部举几部作品

// FormField 单部表单的一个字段。
type FormField struct {
	workField
	Suggestions []string
	Value       string
	// Missing 算资料缺口 (规则见 metadata_gap.go)
	Missing bool
}

// WorkForm 改一部作品的表单。
type WorkForm struct {
	Work     Work
	Fields   []FormField
	Taggable bool
	Tags     []EditTagRow
	TagIDs   []int64
	// Note 哪些不能在这里改
	Note string
}

// Form 改一部作品的表单; 不在片库报 ErrWorkNotFound。
func (s *WorkEditService) Form(ctx context.Context, ref workRef) (WorkForm, error) {
	t, err := editableTable(ref.MediaType)
	if err != nil {
		return WorkForm{}, err
	}
	heads, err := s.works.worksByRef(ctx, []workRef{ref})
	if err != nil {
		return WorkForm{}, err
	}
	head, ok := heads[ref]
	if !ok {
		return WorkForm{}, ErrWorkNotFound
	}
	rule := t.editRule()
	values, err := s.repo.loadFieldValues(ctx, t, []int64{ref.ID}, rule.Fields, false)
	if err != nil {
		return WorkForm{}, err
	}
	current, ok := values[ref.ID]
	if !ok {
		return WorkForm{}, ErrWorkNotFound
	}
	suggestions, err := s.repo.listSuggestions(ctx, t, rule.Fields)
	if err != nil {
		return WorkForm{}, err
	}
	out := WorkForm{Work: head, Taggable: t.TagType != "", Note: rule.Locked}
	if out.Tags, err = s.repo.listEditTags(ctx, t, []int64{ref.ID}); err != nil {
		return WorkForm{}, err
	}
	for _, tag := range out.Tags {
		if tag.Selected > 0 {
			out.TagIDs = append(out.TagIDs, tag.ID)
		}
	}
	slices.Sort(out.TagIDs)
	for i, f := range rule.Fields {
		out.Fields = append(out.Fields, FormField{
			workField: f, Suggestions: suggestions[f.Key], Value: current[i],
			Missing: f.Key == t.DescCol && head.MissingDescription || f.Key == t.DateCol && head.MissingReleaseDate,
		})
	}
	return out, nil
}

// BulkField 批量表单的一个字段。
type BulkField struct {
	workField
	Suggestions []string
	// Filled 选中的里已经填了的有几部
	Filled int32
}

// BulkForm 批量改的表单。
type BulkForm struct {
	Count     int32
	Samples   []Work
	Fields    []BulkField
	FillLimit int32
	Taggable  bool
	Tags      []EditTagRow
}

// BulkForm 批量改同一类作品的表单; 有不在片库的报 invalidQueryError 并点名。
func (s *WorkEditService) BulkForm(ctx context.Context, mediaType string, ids []int64) (BulkForm, error) {
	t, err := editableTable(mediaType)
	if err != nil {
		return BulkForm{}, err
	}
	sorted, err := parseBulkIDs(ids)
	if err != nil {
		return BulkForm{}, err
	}
	fields := slices.DeleteFunc(slices.Clone(t.editRule().Fields), func(f workField) bool { return f.OneByOne })
	values, err := s.repo.loadFieldValues(ctx, t, sorted, fields, false)
	if err != nil {
		return BulkForm{}, err
	}
	if absent := absentWorks(t, sorted, values); absent != "" {
		return BulkForm{}, invalidQueryError(absent)
	}
	suggestions, err := s.repo.listSuggestions(ctx, t, fields)
	if err != nil {
		return BulkForm{}, err
	}
	out := BulkForm{Count: int32(len(sorted)), FillLimit: int32(t.fillLimit()), Taggable: t.TagType != ""}
	if out.Tags, err = s.repo.listEditTags(ctx, t, sorted); err != nil {
		return BulkForm{}, err
	}
	for i, f := range fields {
		field := BulkField{workField: f, Suggestions: suggestions[f.Key]}
		for _, row := range values {
			if row[i] != "" {
				field.Filled++
			}
		}
		out.Fields = append(out.Fields, field)
	}
	out.Samples, err = s.samples(ctx, t, ids)
	return out, err
}

// samples 按选的次序取前几部。
func (s *WorkEditService) samples(ctx context.Context, t mediaTable, ids []int64) ([]Work, error) {
	var refs []workRef
	for _, id := range ids {
		if ref := (workRef{MediaType: t.Type, ID: id}); len(refs) < bulkSampleCount && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	works, err := s.works.worksByRef(ctx, refs)
	if err != nil {
		return nil, err
	}
	var out []Work
	for _, ref := range refs {
		if w, ok := works[ref]; ok {
			out = append(out, w)
		}
	}
	return out, nil
}
