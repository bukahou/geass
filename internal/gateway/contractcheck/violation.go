package contractcheck

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
)

// violation 一处不合契约的地方。
//
// ⛔ 每个字段都只来自契约 (路由模板、参数名、关键字、上限), 不来自请求: 它们会写进日志与给调用方的说明,
// 而且拿来当合并计数的键, 所以取值是有限的。
type violation struct {
	route string // 方法 + 路由模板
	in    string // path / query / header / cookie / body
	field string // 参数名, 或请求体里的字段路径 (facets[].value); 请求体整体有问题时为空
	rule  string // 违反了哪一条: 契约的关键字 (maximum、enum …) 或下面几个
	hint  string // 给人看的说明
}

// 契约关键字之外的几种。
const (
	ruleRequired    = "required"
	ruleEmpty       = "emptyValue"
	ruleType        = "type"
	ruleUnknown     = "unknownField"
	ruleNotJSON     = "json"
	ruleContentType = "contentType"
	ruleOther       = "other"
)

const inBody = "body"

// message 给调用方看的一句话。
func (v violation) message() string {
	switch {
	case v.field == "" && v.in == inBody:
		return "请求体" + v.hint
	case v.in == inBody:
		return "字段 " + v.field + " " + v.hint
	default:
		return "参数 " + v.field + " " + v.hint
	}
}

// violationsIn 把校验库的错误拆成一处一处的 violation。读请求体失败 (超过上限、连接中断) 不算: 那不是契约问题。
func violationsIn(route string, err error) []violation {
	var out []violation
	for _, e := range flatten(err) {
		var reqErr *openapi3filter.RequestError
		if !errors.As(e, &reqErr) {
			out = append(out, violation{route: route, rule: ruleOther, hint: "不符合契约"})
			continue
		}
		if reqErr.Parameter != nil {
			out = append(out, parameterViolations(route, reqErr)...)
		} else {
			out = append(out, bodyViolations(route, reqErr)...)
		}
	}
	return dedupe(out)
}

func parameterViolations(route string, reqErr *openapi3filter.RequestError) []violation {
	p := reqErr.Parameter
	at := violation{route: route, in: p.In, field: p.Name}
	switch {
	case errors.Is(reqErr.Err, openapi3filter.ErrInvalidRequired):
		return []violation{at.with(ruleRequired, "没有填")}
	case errors.Is(reqErr.Err, openapi3filter.ErrInvalidEmptyValue):
		return []violation{at.with(ruleEmpty, "是空的")}
	}
	if leaves := schemaErrors(reqErr.Err); len(leaves) > 0 {
		return schemaViolations(at, p.Schema, leaves)
	}
	var parseErr *openapi3filter.ParseError
	if errors.As(reqErr.Err, &parseErr) {
		return []violation{at.with(ruleType, "类型不对")}
	}
	return []violation{at.with(ruleOther, "不符合契约")}
}

func bodyViolations(route string, reqErr *openapi3filter.RequestError) []violation {
	at := violation{route: route, in: inBody}
	if errors.Is(reqErr.Err, openapi3filter.ErrInvalidRequired) {
		return []violation{at.with(ruleRequired, "没有填")}
	}
	if reqErr.Err == nil { // 只有「请求体类型不在契约里」这一种不带原因
		return []violation{at.with(ruleContentType, "的 Content-Type 不是 application/json")}
	}
	if leaves := schemaErrors(reqErr.Err); len(leaves) > 0 {
		return schemaViolations(at, bodySchema(reqErr.RequestBody), leaves)
	}
	var parseErr *openapi3filter.ParseError
	if errors.As(reqErr.Err, &parseErr) {
		return []violation{at.with(ruleNotJSON, "不是合法的 JSON")}
	}
	return nil // 读请求体失败
}

func (v violation) with(rule, hint string) violation {
	v.rule, v.hint = rule, hint
	return v
}

func bodySchema(body *openapi3.RequestBody) *openapi3.SchemaRef {
	if media := body.Content.Get("application/json"); media != nil {
		return media.Schema
	}
	return nil
}

func schemaViolations(at violation, schema *openapi3.SchemaRef, leaves []*openapi3.SchemaError) []violation {
	out := make([]violation, 0, len(leaves))
	for _, leaf := range leaves {
		path, known := contractPath(schema, leaf.JSONPointer())
		v := at
		switch {
		case path == "":
		case v.field == "", strings.HasPrefix(path, "["):
			v.field += path
		default:
			v.field += "." + path
		}
		if !known || leaf.SchemaField == "properties" { // 后者是 additionalProperties: false 时多出来的字段
			out = append(out, v.with(ruleUnknown, "里有契约没有的字段"))
			continue
		}
		out = append(out, v.with(leaf.SchemaField, ruleHint(leaf)))
	}
	return out
}

// contractPath 把出错位置 (JSON 指针) 写成契约里的字段路径: 数组下标写成 []。
// 走到契约里没有的键就停下并返回 false —— ⛔ 那个键名是请求里带来的, 不能写出去。
func contractPath(schema *openapi3.SchemaRef, pointer []string) (path string, known bool) {
	for _, key := range pointer {
		if property := propertyOf(schema, key); property != nil {
			if path != "" {
				path += "."
			}
			path += key
			schema = property
			continue
		}
		items := itemsOf(schema)
		if _, err := strconv.Atoi(key); items == nil || err != nil {
			return path, false
		}
		path += "[]"
		schema = items
	}
	return path, true
}

// propertyOf 在 schema 与它的 allOf 里找名叫 key 的字段。
func propertyOf(schema *openapi3.SchemaRef, key string) *openapi3.SchemaRef {
	return findSchema(schema, func(s *openapi3.Schema) *openapi3.SchemaRef { return s.Properties[key] })
}

func itemsOf(schema *openapi3.SchemaRef) *openapi3.SchemaRef {
	return findSchema(schema, func(s *openapi3.Schema) *openapi3.SchemaRef { return s.Items })
}

func findSchema(schema *openapi3.SchemaRef, pick func(*openapi3.Schema) *openapi3.SchemaRef) *openapi3.SchemaRef {
	if schema == nil || schema.Value == nil {
		return nil
	}
	if found := pick(schema.Value); found != nil {
		return found
	}
	for _, part := range schema.Value.AllOf {
		if found := findSchema(part, pick); found != nil {
			return found
		}
	}
	return nil
}

// ruleHint 说明违反了哪一条; 写出来的数是契约里的上限下限, 不是请求里的值。
func ruleHint(leaf *openapi3.SchemaError) string {
	s := leaf.Schema
	if s == nil {
		return "不符合契约"
	}
	switch leaf.SchemaField {
	case "required":
		return "没有填"
	case "type":
		return "类型不对"
	case "nullable":
		return "不能是 null"
	case "enum":
		return "不在可选的取值里"
	case "format":
		return "格式不对, 应为 " + s.Format
	case "pattern":
		return "格式不对"
	case "maximum":
		if s.Max != nil {
			return "超过最大值 " + strconv.FormatFloat(*s.Max, 'f', -1, 64)
		}
	case "minimum":
		if s.Min != nil {
			return "小于最小值 " + strconv.FormatFloat(*s.Min, 'f', -1, 64)
		}
	case "maxLength":
		if s.MaxLength != nil {
			return fmt.Sprintf("太长, 最多 %d 个字", *s.MaxLength)
		}
	case "minLength":
		return fmt.Sprintf("太短, 至少 %d 个字", s.MinLength)
	case "maxItems":
		if s.MaxItems != nil {
			return fmt.Sprintf("太多, 最多 %d 项", *s.MaxItems)
		}
	case "minItems":
		return fmt.Sprintf("太少, 至少 %d 项", s.MinItems)
	}
	return "不符合契约"
}

// schemaErrors 取出最里层的 schema 错误: allOf 之类会把真正的原因包在里面。
func schemaErrors(err error) []*openapi3.SchemaError {
	var out []*openapi3.SchemaError
	for _, e := range flatten(err) {
		var leaf *openapi3.SchemaError
		if !errors.As(e, &leaf) {
			continue
		}
		if inner := schemaErrors(leaf.Origin); len(inner) > 0 {
			out = append(out, inner...)
			continue
		}
		out = append(out, leaf)
	}
	return out
}

// flatten 拆开 (可能层层嵌套的) MultiError。
func flatten(err error) []error {
	if err == nil {
		return nil
	}
	if _, single := err.(*openapi3.SchemaError); single {
		return []error{err}
	}
	if _, single := err.(*openapi3filter.RequestError); single {
		return []error{err}
	}
	var many openapi3.MultiError
	if !errors.As(err, &many) {
		return []error{err}
	}
	var out []error
	for _, e := range many {
		out = append(out, flatten(e)...)
	}
	return out
}

// dedupe 同一请求里同一处同一条只留一个 (数组里几项都超长时)。
func dedupe(in []violation) []violation {
	seen := make(map[violation]bool, len(in))
	out := in[:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
