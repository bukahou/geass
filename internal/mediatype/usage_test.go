package mediatype

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// 新加一类作品时, 每一个按类型分派的 switch、每一张按类型写的登记表都要表态:
// 处理它, 或者在上面写明为什么不处理。两种写法 (放在 switch / 登记表的上一行):
//
//	//mediatype:except album song -- 音乐没有观看历史
//	    这几类刻意不在里面。以后新加的类型不在名单里, 测试会失败并指出这一处。
//	//mediatype:overrides -- 其余都按「部」数
//	    只写特例的登记表, 没写的走默认规则。⛔ switch 不能用这一种。
const (
	directiveExcept    = "//mediatype:except"
	directiveOverrides = "//mediatype:overrides"
)

const (
	registryImport = "github.com/bukahou/geass/internal/mediatype"
	contractImport = "github.com/bukahou/geass/gen/openapi/v2"
)

// 还写着类型名字符串的文件: 改成常量时把它从这里删掉。
var literalsAllowed = map[string]string{
	"internal/gateway/v2/library/handler.go": "fetchCards 的 case",
}

// usage 一处按类型分派的代码。
type usage struct {
	path         string
	line         int
	function     string
	isSwitch     bool
	isComparison bool     // 只跟一类比, 不要求写全
	named        []string // 写到的类型 (类型名)
	literals     []string // 直接写成字符串的类型名
}

type sourceFile struct {
	path     string
	file     *ast.File
	fset     *token.FileSet
	comments map[int]string // 行号 → 这一行的整行注释
	registry string         // 本文件里 mediatype 包叫什么; 没引用为空
	contract string
	names    typeConstants
}

// typeConstants 常量名 → 类型名。
type typeConstants struct{ registry, contract map[string]string }

func TestEveryDispatchHandlesEveryType(t *testing.T) {
	seen := 0
	names := loadTypeConstants(t)
	var types []string
	for _, k := range All() {
		types = append(types, k.Name)
	}
	literalsSeen := map[string]bool{}
	for _, src := range parseSources(t, names, "../../internal", "../../cmd") {
		for _, use := range src.usages() {
			seen++
			if len(use.literals) > 0 {
				literalsSeen[use.path] = true
			}
			for _, problem := range src.check(use, types) {
				t.Errorf("%s:%d %s: %s", use.path, use.line, use.function, problem)
			}
		}
	}
	for path := range literalsAllowed {
		if !literalsSeen[path] {
			t.Errorf("%s 里已经没有写成字符串的类型名, 从 literalsAllowed 里删掉", path)
		}
	}
	// 对照: 扫不到东西时上面一条都不会报
	if seen < 30 {
		t.Fatalf("只找到 %d 处按类型分派的代码, 扫描本身可能失灵了", seen)
	}
}

// check 这一处有什么问题。types 是应当逐个表态的全部类型名。
func (s *sourceFile) check(use usage, types []string) []string {
	var problems []string
	except, overrides, bad := s.directivesAbove(use.line, types)
	problems = append(problems, bad...)
	if len(use.literals) > 0 && literalsAllowed[s.path] == "" {
		problems = append(problems, "类型名写成了字符串 "+strings.Join(use.literals, " ")+", 改用 mediatype 的常量")
	}
	if use.isComparison {
		return problems
	}
	if overrides {
		if use.isSwitch {
			problems = append(problems, "switch 不能用 "+directiveOverrides+", 逐个写进 "+directiveExcept)
		}
		return problems
	}
	for _, name := range types {
		handled, exempt := slices.Contains(use.named, name), slices.Contains(except, name)
		switch {
		case !handled && !exempt:
			problems = append(problems, "没有处理 "+name+": 补上这一类, 或在上一行写 "+directiveExcept+" "+name+" -- 原因")
		case handled && exempt:
			problems = append(problems, name+" 已经处理了, 从 "+directiveExcept+" 里删掉")
		}
	}
	return problems
}

// directivesAbove 紧挨在这一行上面的注释里写的声明。
func (s *sourceFile) directivesAbove(line int, types []string) (except []string, overrides bool, bad []string) {
	for l := line - 1; s.comments[l] != ""; l-- {
		text := s.comments[l]
		if !strings.HasPrefix(text, "//mediatype:") {
			continue
		}
		head, reason, _ := strings.Cut(text, " -- ")
		if strings.TrimSpace(reason) == "" {
			bad = append(bad, "「"+text+"」没有写原因 (格式: … -- 原因)")
		}
		fields := strings.Fields(head)
		switch {
		case fields[0] == directiveOverrides && len(fields) == 1:
			overrides = true
		case fields[0] == directiveExcept && len(fields) > 1:
			for _, name := range fields[1:] {
				if !slices.Contains(types, name) {
					bad = append(bad, "「"+text+"」里的 "+name+" 不是登记过的类型名")
				}
				except = append(except, name)
			}
		default:
			bad = append(bad, "看不懂的声明「"+text+"」")
		}
	}
	return except, overrides, bad
}
