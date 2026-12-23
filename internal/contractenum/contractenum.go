// Package contractenum 给测试读对外契约里的枚举: 生成代码里只有常量, 没有「全部取值」, 逐个核对时要从源码里取。
package contractenum

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

// Values 契约 v2 里枚举 typeName 的全部取值: 生成的常量名 → 值。一个都没有时测试失败。
func Values(t testing.TB, typeName string) map[string]string {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	generated := filepath.Join(filepath.Dir(here), "../../gen/openapi/v2/gateway_v2.gen.go")
	file, err := parser.ParseFile(token.NewFileSet(), generated, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			constant := spec.(*ast.ValueSpec)
			if typ, ok := constant.Type.(*ast.Ident); !ok || typ.Name != typeName || len(constant.Values) != 1 {
				continue
			}
			if literal, ok := constant.Values[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				values[constant.Names[0].Name] = value
			}
		}
	}
	if len(values) == 0 {
		t.Fatalf("契约生成代码里没有找到枚举 %s", typeName)
	}
	return values
}
