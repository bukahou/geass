package middleware

import (
	"bufio"
	"os"
	"regexp"
	"strings"
	"testing"
)

// ⭐ Test可选登录_契约与网关一致: 契约里标了 `security: [{}, bearerAuth]` 的 v2 操作 ⇔ 网关判为可选登录。
//
// 两处各写一份 (gateway-v2.yaml 与 GEASS_GATEWAY_REST_OPTIONAL_AUTH_PREFIXES + 成人 / admin 前缀),
// 只改一处 = 契约说"访客可用"而网关 401, 或契约说"要登录"而网关放行。这里把两份对起来。
//
// ⚠️ 行扫描而不是 YAML 解析 (不为一个测试引入直接依赖): 依赖契约的固定缩进
// (路径 2 空格 / 操作 4 空格 / 操作内 6 空格), 那是 lint_openapi 与 oapi-codegen 共同约束的格式。
// 阳性对照: 至少扫出 1 个可选、1 个必须登录的 v2 操作, 否则说明扫描规则坏了。
func Test可选登录_契约与网关一致(t *testing.T) {
	f, err := os.Open("../../../api/openapi/gateway-v2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	c := prodPrefixes(t)
	mw := NewRESTAuth(stubAuth{}, stubPerms{}, nil, nil, c.RESTRolePrefixList(), c.RESTAdminPrefixList(), nil,
		WithOptionalAuthPrefixes(c.RESTOptionalAuthPrefixList()))

	pathRe := regexp.MustCompile(`^  (/api/v2/\S+):$`)
	opRe := regexp.MustCompile(`^    (get|post|put|delete|patch):$`)
	type op struct {
		path, method string
		optional     bool
	}
	var ops []op
	var path string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ln := sc.Text()
		if m := pathRe.FindStringSubmatch(ln); m != nil {
			path = m[1]
			continue
		}
		if !strings.HasPrefix(ln, "  ") || (len(ln) > 2 && ln[2] != ' ') {
			path = "" // 离开 v2 路径块 (下一个非 v2 路径 / components)
		}
		if path == "" {
			continue
		}
		if m := opRe.FindStringSubmatch(ln); m != nil {
			ops = append(ops, op{path: path, method: m[1]})
			continue
		}
		if ln == "      - {}" && len(ops) > 0 && ops[len(ops)-1].path == path {
			ops[len(ops)-1].optional = true
		}
	}

	var nOpt, nReq int
	for _, o := range ops {
		// 路径参数换成一个具体值, 前缀判断按真实请求的形状走
		concrete := regexp.MustCompile(`\{mediaType\}`).ReplaceAllString(o.path, "anime")
		concrete = regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(concrete, "1")
		got := mw.isOptionalAuth(concrete)
		if got != o.optional {
			t.Errorf("%s %s: 契约 optional=%v, 网关 isOptionalAuth=%v", strings.ToUpper(o.method), o.path, o.optional, got)
		}
		if o.optional {
			nOpt++
		} else {
			nReq++
		}
	}
	if nOpt == 0 || nReq == 0 {
		t.Fatalf("阳性对照失败: 扫出可选 %d / 必须登录 %d 个 v2 操作, 扫描规则坏了", nOpt, nReq)
	}
	t.Logf("v2 操作: 可选登录 %d / 必须登录 %d", nOpt, nReq)
}
