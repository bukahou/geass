package admin

import (
	"fmt"

	adminv1 "github.com/bukahou/geass/gen/admin/v1"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

var fieldKindEnums = map[api.AdminFieldKind]adminv1.FieldKind{
	api.AdminFieldKindText:        adminv1.FieldKind_FIELD_KIND_TEXT,
	api.AdminFieldKindLongText:    adminv1.FieldKind_FIELD_KIND_LONG_TEXT,
	api.AdminFieldKindNames:       adminv1.FieldKind_FIELD_KIND_NAMES,
	api.AdminFieldKindDate:        adminv1.FieldKind_FIELD_KIND_DATE,
	api.AdminFieldKindPartialDate: adminv1.FieldKind_FIELD_KIND_PARTIAL_DATE,
	api.AdminFieldKindNumber:      adminv1.FieldKind_FIELD_KIND_NUMBER,
	api.AdminFieldKindOption:      adminv1.FieldKind_FIELD_KIND_OPTION,
	api.AdminFieldKindOptionList:  adminv1.FieldKind_FIELD_KIND_OPTION_LIST,
}

func toEditField(f *adminv1.EditField) (api.AdminEditField, error) {
	kind, ok := contractKey(fieldKindEnums, f.GetKind())
	if !ok {
		return api.AdminEditField{}, fmt.Errorf("字段 %s 的形式不认识: %v", f.GetKey(), f.GetKind())
	}
	out := api.AdminEditField{
		Key: f.GetKey(), Label: f.GetLabel(), Kind: kind, Required: f.GetRequired(), Wide: f.GetWide(), Hint: shared.OptStr(f.GetHint()),
	}
	if n := f.GetMaxLength(); n > 0 {
		out.MaxLength = &n
	}
	if n := f.GetMaxNumber(); n > 0 {
		out.MaxNumber = &n
	}
	if len(f.GetOptions()) > 0 {
		options := make([]api.AdminFieldOption, 0, len(f.GetOptions()))
		for _, o := range f.GetOptions() {
			options = append(options, api.AdminFieldOption{Value: o.GetValue(), Label: o.GetLabel()})
		}
		out.Options = &options
	}
	if s := f.GetSuggestions(); len(s) > 0 {
		out.Suggestions = &s
	}
	return out, nil
}

// toEditTags 没有标签库的类型给 nil (响应里没有这个字段)。
func toEditTags(taggable bool, tags []*adminv1.EditTag) *[]api.AdminEditTag {
	if !taggable {
		return nil
	}
	out := make([]api.AdminEditTag, 0, len(tags))
	for _, t := range tags {
		out = append(out, api.AdminEditTag{Id: t.GetId(), Name: t.GetName(), Works: t.GetWorks(), SelectedWorks: t.GetSelectedWorks()})
	}
	return &out
}

func toWorkForm(m *adminv1.GetWorkFormResponse) (api.AdminWorkForm, error) {
	work, err := toWork(m.GetWork())
	if err != nil {
		return api.AdminWorkForm{}, err
	}
	out := api.AdminWorkForm{
		Work: work, Note: m.GetNote(), Tags: toEditTags(m.GetTaggable(), m.GetTags()),
		TagIds: append([]int64{}, m.GetTagIds()...), Fields: make([]api.AdminWorkFormField, 0, len(m.GetFields())),
	}
	for _, f := range m.GetFields() {
		field, err := toEditField(f.GetField())
		if err != nil {
			return api.AdminWorkForm{}, err
		}
		out.Fields = append(out.Fields, api.AdminWorkFormField{Field: field, Value: f.GetValue(), Missing: f.GetMissing()})
	}
	return out, nil
}

func toBulkForm(mt api.MediaType, m *adminv1.GetBulkFormResponse) (api.AdminBulkForm, error) {
	out := api.AdminBulkForm{
		MediaType: mt, Private: shared.IsAdultType(mt), Count: m.GetCount(), FillLimit: m.GetFillLimit(), Tags: toEditTags(m.GetTaggable(), m.GetTags()),
		Samples: make([]api.AdminWork, 0, len(m.GetSamples())), Fields: make([]api.AdminBulkFormField, 0, len(m.GetFields())),
	}
	for _, w := range m.GetSamples() {
		work, err := toWork(w)
		if err != nil {
			return api.AdminBulkForm{}, err
		}
		out.Samples = append(out.Samples, work)
	}
	for _, f := range m.GetFields() {
		field, err := toEditField(f.GetField())
		if err != nil {
			return api.AdminBulkForm{}, err
		}
		out.Fields = append(out.Fields, api.AdminBulkFormField{Field: field, Filled: f.GetFilled()})
	}
	return out, nil
}

func toSaveResult(o *adminv1.SaveOutcome) api.AdminSaveResult {
	out := api.AdminSaveResult{Changed: o.GetChanged(), Unchanged: o.GetUnchanged()}
	if s := o.GetStaleSeconds(); s > 0 {
		out.StaleSeconds = &s
	}
	return out
}

func toWorkSelection(m *adminv1.ListWorkSelectionResponse) (api.AdminWorkSelection, error) {
	out := api.AdminWorkSelection{Items: make([]api.AdminWorkRef, 0, len(m.GetItems()))}
	for _, it := range m.GetItems() {
		mt := shared.ContractMediaType(it.GetMediaType())
		if mt == "" {
			return api.AdminWorkSelection{}, fmt.Errorf("不认识的作品类型: %q", it.GetMediaType())
		}
		out.Items = append(out.Items, api.AdminWorkRef{MediaType: mt, MediaId: it.GetMediaId()})
	}
	return out, nil
}
