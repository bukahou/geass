package admin

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	"github.com/bukahou/geass/pkg/identity"
)

var fieldKindEnums = map[fieldKind]adminv1.FieldKind{
	kindText:        adminv1.FieldKind_FIELD_KIND_TEXT,
	kindLongText:    adminv1.FieldKind_FIELD_KIND_LONG_TEXT,
	kindNames:       adminv1.FieldKind_FIELD_KIND_NAMES,
	kindDate:        adminv1.FieldKind_FIELD_KIND_DATE,
	kindPartialDate: adminv1.FieldKind_FIELD_KIND_PARTIAL_DATE,
	kindNumber:      adminv1.FieldKind_FIELD_KIND_NUMBER,
	kindOption:      adminv1.FieldKind_FIELD_KIND_OPTION,
	kindOptionList:  adminv1.FieldKind_FIELD_KIND_OPTION_LIST,
}

// ListWorkSelection 选中全部 / 逐个补。
func (a *API) ListWorkSelection(ctx context.Context, req *connect.Request[adminv1.ListWorkSelectionRequest]) (*connect.Response[adminv1.ListWorkSelectionResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	q, err := workQueryOf(req.Msg.GetFilter())
	if err != nil {
		return nil, workError(ctx, err)
	}
	refs, err := a.works.Selection(ctx, q)
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.ListWorkSelectionResponse{Items: make([]*adminv1.WorkRef, len(refs))}
	for i, ref := range refs {
		resp.Items[i] = &adminv1.WorkRef{MediaType: ref.MediaType, MediaId: ref.ID}
	}
	return connect.NewResponse(resp), nil
}

// GetWorkForm 改一部作品的表单。
func (a *API) GetWorkForm(ctx context.Context, req *connect.Request[adminv1.GetWorkFormRequest]) (*connect.Response[adminv1.GetWorkFormResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	form, err := a.edits.Form(ctx, workRef{MediaType: req.Msg.GetMediaType(), ID: req.Msg.GetMediaId()})
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.GetWorkFormResponse{Work: workToProto(form.Work), Taggable: form.Taggable, Tags: editTagsToProto(form.Tags), TagIds: form.TagIDs, Note: form.Note}
	for _, f := range form.Fields {
		resp.Fields = append(resp.Fields, &adminv1.WorkFormField{Field: fieldToProto(f.workField, f.Suggestions), Value: f.Value, Missing: f.Missing})
	}
	return connect.NewResponse(resp), nil
}

// SaveWork 改一部作品。操作人取自网关注入的身份, ⛔ 不收请求体里的。
func (a *API) SaveWork(ctx context.Context, req *connect.Request[adminv1.SaveWorkRequest]) (*connect.Response[adminv1.SaveWorkResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	actor, err := identity.UserIDFromHeader(req.Header())
	if err != nil {
		return nil, err
	}
	in := req.Msg
	edit := WorkEdit{AddTags: in.GetAddTagIds(), RemoveTags: in.GetRemoveTagIds()}
	for _, c := range in.GetChanges() {
		edit.Changes = append(edit.Changes, FieldChange{Key: c.GetKey(), From: c.GetFrom(), To: c.GetTo()})
	}
	out, err := a.edits.Save(ctx, actor, workRef{MediaType: in.GetMediaType(), ID: in.GetMediaId()}, edit)
	if err != nil {
		return nil, workError(ctx, err)
	}
	return connect.NewResponse(&adminv1.SaveWorkResponse{Outcome: outcomeToProto(out)}), nil
}

// GetBulkForm 批量改的表单。
func (a *API) GetBulkForm(ctx context.Context, req *connect.Request[adminv1.GetBulkFormRequest]) (*connect.Response[adminv1.GetBulkFormResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	form, err := a.edits.BulkForm(ctx, req.Msg.GetMediaType(), req.Msg.GetMediaIds())
	if err != nil {
		return nil, workError(ctx, err)
	}
	resp := &adminv1.GetBulkFormResponse{Count: form.Count, FillLimit: form.FillLimit, Taggable: form.Taggable, Tags: editTagsToProto(form.Tags)}
	for _, w := range form.Samples {
		resp.Samples = append(resp.Samples, workToProto(w))
	}
	for _, f := range form.Fields {
		resp.Fields = append(resp.Fields, &adminv1.BulkFormField{Field: fieldToProto(f.workField, f.Suggestions), Filled: f.Filled})
	}
	return connect.NewResponse(resp), nil
}

// SaveWorks 批量改。
func (a *API) SaveWorks(ctx context.Context, req *connect.Request[adminv1.SaveWorksRequest]) (*connect.Response[adminv1.SaveWorksResponse], error) {
	if err := requireAdmin(req); err != nil {
		return nil, err
	}
	actor, err := identity.UserIDFromHeader(req.Header())
	if err != nil {
		return nil, err
	}
	in := req.Msg
	edit := BulkEdit{AddTags: in.GetAddTagIds(), RemoveTags: in.GetRemoveTagIds()}
	if f := in.GetFill(); f != nil {
		edit.Fill = &FieldFill{Key: f.GetKey(), Value: f.GetValue(), Overwrite: f.GetOverwrite(), Filled: f.GetFilled()}
	}
	out, err := a.edits.SaveAll(ctx, actor, in.GetMediaType(), in.GetMediaIds(), edit)
	if err != nil {
		return nil, workError(ctx, err)
	}
	return connect.NewResponse(&adminv1.SaveWorksResponse{Outcome: outcomeToProto(out)}), nil
}

func fieldToProto(f workField, suggestions []string) *adminv1.EditField {
	out := &adminv1.EditField{
		Key: f.Key, Label: f.Label, Kind: fieldKindEnums[f.Kind], Required: f.Required, MaxLength: int32(f.MaxLength), MaxNumber: int32(f.MaxNumber),
		Suggestions: suggestions, Hint: f.Hint, Wide: f.Wide,
	}
	for _, o := range f.Options {
		out.Options = append(out.Options, &adminv1.FieldOption{Value: o.Value, Label: o.Label})
	}
	return out
}

func editTagsToProto(tags []EditTagRow) []*adminv1.EditTag {
	out := make([]*adminv1.EditTag, len(tags))
	for i, t := range tags {
		out[i] = &adminv1.EditTag{Id: t.ID, Name: t.Name, Works: t.Works, SelectedWorks: t.Selected}
	}
	return out
}

func outcomeToProto(o SaveOutcome) *adminv1.SaveOutcome {
	return &adminv1.SaveOutcome{Changed: o.Changed, Unchanged: o.Unchanged, StaleSeconds: int32(o.StaleFor / time.Second)}
}

// editError 改资料特有的几种拒绝; 不是这几种时给 nil。
//   - 被别人改过 → Aborted, 明细里是哪几项、现在是什么
//   - 撞名 → AlreadyExists
func editError(err error) error {
	var (
		conflict editConflictError
		taken    nameTakenError
	)
	switch {
	case errors.As(err, &conflict):
		out := connect.NewError(connect.CodeAborted, conflict)
		items := &adminv1.EditConflict{}
		for _, it := range conflict.Items {
			items.Items = append(items.Items, &adminv1.EditConflict_Item{
				Key: it.Field.Key, Label: it.Field.Label, Current: it.Current, CurrentText: it.Field.display(it.Current),
			})
		}
		if detail, detailErr := connect.NewErrorDetail(items); detailErr == nil {
			out.AddDetail(detail)
		}
		return out
	case errors.As(err, &taken):
		return connect.NewError(connect.CodeAlreadyExists, taken)
	}
	return nil
}
