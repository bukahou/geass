package contractcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	contract "github.com/bukahou/geass/api/openapi"
)

// 契约里每个 v2 接口都扫一遍: 按契约造一个合格的请求 (应放行); 再对每个参数、每个请求体字段的每条约束
// 各造一个只错这一处的请求 (应记下的正是这个接口、这个字段、这一条)。
//
// 守的是「契约里写了的约束真的有人执行」: 新加的接口与约束自动进来。
func TestEveryContractConstraintIsChecked(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData(contract.GatewayV2)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("契约不合法: %v", err)
	}
	h := newHarness(t, contract.GatewayV2, ModeLog, nil)
	operations, checked := 0, map[string]int{}
	for path, item := range doc.Paths.Map() {
		if !strings.HasPrefix(path, "/api/v2/") {
			continue
		}
		for method, op := range item.Operations() {
			operations++
			route := method + " " + path
			good := sampleRequest(path, op)
			target, body := good.build(t)
			h.logs.Reset()
			h.do(method, target, body)
			if got := h.entries(t); len(got) != 0 {
				t.Errorf("%s: 按契约造的请求应放行: %s %s → %v", route, target, body, got)
				continue
			}
			for _, bad := range good.breakEach(op) {
				target, body := bad.build(t)
				h.Checker.report.pending = map[reportKey]int{}
				h.logs.Reset()
				h.do(method, target, body)
				got := h.entries(t)
				if len(got) != 1 || got[0]["route"] != route || got[0]["in"] != bad.in || got[0]["field"] != bad.field || !slices.Contains(bad.rules, fmt.Sprint(got[0]["rule"])) {
					t.Errorf("%s: %s %s 应记下 %s %s 的 %v, 得到 %v", route, target, body, bad.in, bad.field, bad.rules, got)
				}
				checked[bad.rules[0]]++
			}
		}
	}
	// 阳性对照: 真的扫到了东西, 每一类约束都有
	for _, rule := range []string{"required", "type", "enum", "minimum", "maximum", "minLength", "maxLength", "maxItems"} {
		if checked[rule] == 0 {
			t.Errorf("一条 %s 都没扫到", rule)
		}
	}
	if operations < 90 {
		t.Errorf("只扫到 %d 个接口", operations)
	}
	t.Logf("%d 个接口, 约束 %v", operations, checked)
}

// request 一个待造的请求。body 为 nil = 没有请求体。
type request struct {
	path      string
	params    map[string]string // 路径参数
	query     url.Values
	body      map[string]any
	in, field string   // 坏在哪
	rules     []string // 可接受的归因
}

func (q request) build(t *testing.T) (target, body string) {
	t.Helper()
	target = q.path
	for name, value := range q.params {
		target = strings.ReplaceAll(target, "{"+name+"}", url.PathEscape(value))
	}
	if len(q.query) > 0 {
		target += "?" + q.query.Encode()
	}
	if q.body != nil {
		raw, err := json.Marshal(q.body)
		if err != nil {
			t.Fatal(err)
		}
		body = string(raw)
	}
	return target, body
}

func (q request) clone() request {
	params := map[string]string{}
	for k, v := range q.params {
		params[k] = v
	}
	query := url.Values{}
	for k, v := range q.query {
		query[k] = slices.Clone(v)
	}
	q.params, q.query = params, query
	if q.body != nil {
		raw, _ := json.Marshal(q.body)
		q.body = map[string]any{}
		_ = json.Unmarshal(raw, &q.body)
	}
	return q
}

// sampleRequest 按契约造合格的请求: 全部参数与字段都带上。
func sampleRequest(path string, op *openapi3.Operation) request {
	q := request{path: path, params: map[string]string{}, query: url.Values{}}
	for _, p := range op.Parameters {
		value := fmt.Sprint(sampleValue(p.Value.Schema))
		if p.Value.Name == "mediaType" {
			value = "movie" // 动画的组合筛选另有一条写死的路径, 换成没有专用路径的一类
		}
		if p.Value.In == "path" {
			q.params[p.Value.Name] = value
		} else {
			q.query.Set(p.Value.Name, value)
		}
	}
	if op.RequestBody != nil {
		q.body = sampleValue(bodySchema(op.RequestBody.Value)).(map[string]any)
	}
	return q
}

func sampleValue(ref *openapi3.SchemaRef) any {
	s := ref.Value
	if len(s.AllOf) > 0 {
		out := map[string]any{}
		for _, part := range s.AllOf {
			v := sampleValue(part)
			m, ok := v.(map[string]any)
			if !ok {
				return v
			}
			for k, x := range m {
				out[k] = x
			}
		}
		return out
	}
	switch {
	case len(s.Enum) > 0:
		return s.Enum[0]
	case s.Type.Is("integer"):
		if s.Min != nil && *s.Min > 1 {
			return int(*s.Min)
		}
		return 1
	case s.Type.Is("boolean"):
		return true
	case s.Type.Is("array"):
		return []any{sampleValue(s.Items)}
	case s.Type.Is("object"):
		out := map[string]any{}
		for name, p := range s.Properties {
			out[name] = sampleValue(p)
		}
		return out
	case s.Format == "uuid":
		return "00000000-0000-0000-0000-000000000000"
	case s.Format == "date":
		return "2000-01-31"
	}
	return "a"
}

// breakEach 对每条约束各造一个只错这一处的请求。
func (q request) breakEach(op *openapi3.Operation) []request {
	var out []request
	for _, p := range op.Parameters {
		name, in := p.Value.Name, p.Value.In
		set := func(value string, rules ...string) {
			b := q.clone()
			b.in, b.field, b.rules = in, name, rules
			if in == "path" {
				b.params[name] = value
			} else {
				b.query.Set(name, value)
			}
			out = append(out, b)
		}
		if p.Value.Required && in == "query" {
			b := q.clone()
			b.in, b.field, b.rules = in, name, []string{"required"}
			b.query.Del(name)
			out = append(out, b)
		}
		for _, bad := range badValues(p.Value.Schema.Value) {
			set(fmt.Sprint(bad.value), bad.rules...)
		}
	}
	if op.RequestBody != nil {
		out = append(out, q.breakBody(bodySchema(op.RequestBody.Value), nil, "")...)
	}
	return out
}

// breakBody 沿着请求体的字段往下走。at 是到当前对象的取法, prefix 是它的字段路径。
func (q request) breakBody(ref *openapi3.SchemaRef, at []any, prefix string) []request {
	var out []request
	s := ref.Value
	for _, part := range s.AllOf {
		out = append(out, q.breakBody(part, at, prefix)...)
	}
	for name, p := range s.Properties {
		field := strings.TrimPrefix(prefix+"."+name, ".")
		change := func(edit func(object map[string]any), rules ...string) {
			b := q.clone()
			b.in, b.field, b.rules = "body", field, rules
			edit(dig(b.body, at))
			out = append(out, b)
		}
		if slices.Contains(s.Required, name) {
			change(func(o map[string]any) { delete(o, name) }, "required")
		}
		for _, bad := range badValues(p.Value) {
			change(func(o map[string]any) { o[name] = bad.value }, bad.rules...)
		}
		if p.Value.Type.Is("object") {
			out = append(out, q.breakBody(p, append(slices.Clone(at), name), field)...)
		}
		if p.Value.Type.Is("array") && p.Value.Items.Value.Type.Is("object") {
			out = append(out, q.breakBody(p.Value.Items, append(slices.Clone(at), name, 0), field+"[]")...)
		}
	}
	return out
}

func dig(body map[string]any, at []any) map[string]any {
	var cur any = body
	for _, step := range at {
		if i, ok := step.(int); ok {
			cur = cur.([]any)[i]
			continue
		}
		cur = cur.(map[string]any)[step.(string)]
	}
	return cur.(map[string]any)
}

type badValue struct {
	value any
	rules []string
}

func badValues(s *openapi3.Schema) []badValue {
	var out []badValue
	add := func(value any, rules ...string) { out = append(out, badValue{value, rules}) }
	for _, part := range s.AllOf {
		out = append(out, badValues(part.Value)...)
	}
	switch {
	case len(s.Enum) > 0:
		add("不在里面", "enum")
	case s.Type.Is("integer"), s.Type.Is("boolean"):
		add("不是这个类型", "type")
	}
	if s.Min != nil {
		add(int64(*s.Min)-1, "minimum")
	}
	if s.Max != nil {
		add(int64(*s.Max)+1, "maximum")
	}
	if s.MinLength > 0 {
		add("", "minLength")
	}
	if s.MaxLength != nil {
		add(strings.Repeat("字", int(*s.MaxLength)+1), "maxLength")
	}
	if s.MaxItems != nil {
		item := sampleValue(s.Items)
		add(slices.Repeat([]any{item}, int(*s.MaxItems)+1), "maxItems")
	}
	if s.Format == "uuid" {
		add("不是编号", "format")
	}
	return out
}
