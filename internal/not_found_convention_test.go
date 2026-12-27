package internal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// 约定: 返回【一个】东西 (*T) 的函数, 没有就返回能用 errors.Is 认出的错误 (取一行的查询是 gorm.ErrRecordNotFound),
// 「没有」是正常情况时返回 (值, 有没有, error)。⛔ 不写 return nil, nil —— 调用方漏判一次就是空指针,
// 或者把「没有」当成查成了往下走; 而编译器与代码审查都看不出漏判。
//
// 返回切片 / map 的函数不在此列: 空集合本来就是合法的答案。

// nilNilAllowed 例外: 这里的 nil 是「没有这一项要传」, 不是「没查到」, 且调用方原样往下传、不解引用。
// 键 = 文件 (相对 internal/) + 函数名。
var nilNilAllowed = map[string]string{
	"gateway/v2/library/endpoints.go containsMediaParam": "请求没带 mediaType / mediaId = 不问片单归属",
	"gateway/v2/browse/voice_home.go optEnumFromProto":   "零值枚举 = 响应里省略这个可选字段",
	// 身份内核的存储约定 (account.Store): 没有就是 nil 与 nil, 由它的契约测试核对; 调用方只有内核自己
	"user/repository/social_account_store.go GetIdentity": "身份内核的约定: 没有这个上游身份",
	"user/repository/social_account_store.go GetUserByID": "身份内核的约定: 没有这个第三方账号",
}

// nilNilSkipped 不在这条约定里的文件 (相对 internal/ 的前缀): 后台的查询另有自己的写法。
var nilNilSkipped = []string{"admin/", "user/repository/account_admin"}

// nilNilReturns 源码里「返回 *T 与 error、却 return nil, nil」的函数名 (含方法与函数字面量, 后者记所在函数的名字)。
func nilNilReturns(t *testing.T, path string, src any) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	var scan func(name string, typ *ast.FuncType, body *ast.BlockStmt)
	scan = func(name string, typ *ast.FuncType, body *ast.BlockStmt) {
		if body == nil {
			return
		}
		watched := returnsPointerAndError(typ)
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				scan(name, n.Type, n.Body) // 它的 return 属于它自己的签名
				return false
			case *ast.ReturnStmt:
				if watched && len(n.Results) == 2 && isNil(n.Results[0]) && isNil(n.Results[1]) {
					found = append(found, name)
				}
			}
			return true
		})
	}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			scan(fn.Name.Name, fn.Type, fn.Body)
		}
	}
	return found
}

func returnsPointerAndError(typ *ast.FuncType) bool {
	if typ.Results == nil || typ.Results.NumFields() != 2 {
		return false
	}
	var kinds []ast.Expr
	for _, f := range typ.Results.List {
		for range max(len(f.Names), 1) {
			kinds = append(kinds, f.Type)
		}
	}
	_, pointer := kinds[0].(*ast.StarExpr)
	last, ok := kinds[1].(*ast.Ident)
	return pointer && ok && last.Name == "error"
}

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

func Test取一个东西_没有时不返回nil_nil(t *testing.T) {
	unused := make(map[string]bool, len(nilNilAllowed))
	for key := range nilNilAllowed {
		unused[key] = true
	}
	files := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		path = filepath.ToSlash(path)
		for _, prefix := range nilNilSkipped {
			if strings.HasPrefix(path, prefix) {
				return nil
			}
		}
		files++
		for _, fn := range nilNilReturns(t, path, nil) {
			key := path + " " + fn
			if _, ok := nilNilAllowed[key]; !ok {
				t.Errorf("%s 用 return nil, nil 表示「没有」: 改成返回 gorm.ErrRecordNotFound (或本层的哨兵错误), 或 (值, 有没有, error)", key)
			}
			delete(unused, key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range unused {
		t.Errorf("例外名单里的 %s 已经没有 nil, nil 了, 删掉这一项", key)
	}
	if files < 100 {
		t.Fatalf("只扫到 %d 个文件, 目录不对", files)
	}
}

// 对照: 扫描器认得出要抓的写法, 也不误抓空集合与 (nil, nil, err)。
func Test取一个东西_扫描器自检(t *testing.T) {
	const src = `package p
func (r *repo) GetByID(id int64) (*Row, error) { if missing { return nil, nil }; return &Row{}, nil }
func outer() error { f := func() (x *Row, err error) { return nil, nil }; _ = f; return nil }
func list() ([]*Row, error) { return nil, nil }
func byID() (map[int64]*Row, error) { return nil, nil }
func open() (*Row, *Row, error) { return nil, nil, err }
func fail() (*Row, error) { return nil, err }
`
	got := strings.Join(nilNilReturns(t, "p.go", src), ",")
	if got != "GetByID,outer" {
		t.Fatalf("应只抓到 GetByID,outer, 实际 %q", got)
	}
}
