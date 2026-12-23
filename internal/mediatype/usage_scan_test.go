package mediatype

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/contractenum"
)

// usages 找出这个文件里按类型分派的地方: switch、以类型为键的 map、列着两个以上类型的切片。
func (s *sourceFile) usages() []usage {
	var out []usage
	// nameOf 一个表达式写的是哪一类。
	nameOf := func(e ast.Expr) (name string, literal bool) {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			pkg, ok := x.X.(*ast.Ident)
			switch {
			case !ok:
			case pkg.Name == s.registry && s.registry != "":
				return s.names.registry[x.Sel.Name], false
			case pkg.Name == s.contract && s.contract != "":
				return s.names.contract[x.Sel.Name], false
			}
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				value, _ := strconv.Unquote(x.Value)
				if k, ok := Find(value); ok {
					return k.Name, true
				}
				if k, ok := FindPublic(value); ok {
					return k.Name, true
				}
			}
		}
		return "", false
	}
	add := func(use *usage, e ast.Expr) {
		name, literal := nameOf(e)
		if name == "" {
			return
		}
		if !slices.Contains(use.named, name) {
			use.named = append(use.named, name)
		}
		if literal {
			use.literals = append(use.literals, name)
		}
	}
	function := ""
	at := func(n ast.Node) usage {
		return usage{path: s.path, line: s.fset.Position(n.Pos()).Line, function: function}
	}
	visit := func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SwitchStmt:
			use := at(x)
			use.isSwitch = true
			for _, clause := range x.Body.List {
				for _, e := range clause.(*ast.CaseClause).List {
					ast.Inspect(e, func(inner ast.Node) bool {
						if expr, ok := inner.(ast.Expr); ok {
							add(&use, expr)
						}
						return true
					})
				}
			}
			if len(use.named) > 0 {
				out = append(out, use)
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				for _, side := range []ast.Expr{x.X, x.Y} {
					if name, literal := nameOf(side); literal {
						use := at(x)
						use.isComparison, use.literals = true, []string{name}
						out = append(out, use)
					}
				}
			}
		case *ast.CompositeLit:
			use := at(x)
			for _, elt := range x.Elts {
				switch e := elt.(type) {
				case *ast.KeyValueExpr:
					if _, isMap := x.Type.(*ast.MapType); isMap {
						add(&use, e.Key)
					}
				case *ast.CompositeLit: // 每一行是一个结构体, 其中一项是类型
					for _, field := range e.Elts {
						if kv, ok := field.(*ast.KeyValueExpr); ok {
							field = kv.Value
						}
						if _, literal := field.(*ast.BasicLit); !literal {
							add(&use, field)
						}
					}
				default:
					add(&use, elt)
				}
			}
			_, isMap := x.Type.(*ast.MapType)
			_, isSlice := x.Type.(*ast.ArrayType)
			if (isMap && len(use.named) > 0) || (isSlice && len(use.named) > 1) {
				out = append(out, use)
			}
		}
		return true
	}
	for _, decl := range s.file.Decls {
		function = declarationName(decl)
		ast.Inspect(decl, visit)
	}
	return out
}

// declarationName 顶层声明的名字; 一组 var 取第一个。
func declarationName(decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name
	case *ast.GenDecl:
		if len(d.Specs) > 0 {
			if v, ok := d.Specs[0].(*ast.ValueSpec); ok {
				return v.Names[0].Name
			}
		}
	}
	return ""
}

func parseSources(t *testing.T, names typeConstants, roots ...string) []*sourceFile {
	t.Helper()
	var out []*sourceFile
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			out = append(out, parseSource(t, names, path, nil))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func parseSource(t *testing.T, names typeConstants, path string, content any) *sourceFile {
	t.Helper()
	src := &sourceFile{path: strings.TrimPrefix(filepath.ToSlash(path), "../../"), fset: token.NewFileSet(), comments: map[int]string{}, names: names}
	var err error
	if src.file, err = parser.ParseFile(src.fset, path, content, parser.ParseComments); err != nil {
		t.Fatal(err)
	}
	for _, group := range src.file.Comments {
		for _, c := range group.List {
			src.comments[src.fset.Position(c.Pos()).Line] = c.Text
		}
	}
	for _, spec := range src.file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		switch path {
		case registryImport:
			src.registry = localName(spec, "mediatype")
		case contractImport:
			src.contract = localName(spec, "gatewayv2api")
		}
	}
	return src
}

func localName(spec *ast.ImportSpec, packageName string) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	return packageName
}

// loadTypeConstants 本包与契约枚举 MediaType 的常量各是哪一类。契约里多出来的取值由 TestContractEnum 报, 这里跳过。
func loadTypeConstants(t *testing.T) typeConstants {
	t.Helper()
	names := typeConstants{registry: map[string]string{}, contract: map[string]string{}}
	for constant, public := range contractenum.Values(t, "MediaType") {
		if k, ok := FindPublic(public); ok {
			names.contract[constant] = k.Name
		}
	}
	file, err := parser.ParseFile(token.NewFileSet(), "mediatype.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok && len(spec.Values) == 1 {
			if literal, ok := spec.Values[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				names.registry[spec.Names[0].Name], _ = strconv.Unquote(literal.Value)
			}
		}
		return true
	})
	return names
}
