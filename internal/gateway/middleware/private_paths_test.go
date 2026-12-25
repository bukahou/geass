package middleware

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/mediatype"
)

func openPaths(public, adult []string) []string {
	return NewRESTAuth(nil, nil, nil, public, adult, nil, nil).OpenPrivatePaths()
}

// 默认配置把每个私密类型都拦住; 漏哪一条就报哪一条。
func TestOpenPrivatePaths(t *testing.T) {
	c := prodPrefixes(t)
	public, adult := c.RESTPublicPrefixList(), c.RESTRolePrefixList()
	if got := openPaths(public, adult); len(got) != 0 {
		t.Fatalf("默认配置漏了 %v: 补进 GEASS_GATEWAY_REST_ROLE_PREFIXES 的默认值, 部署里覆盖了它的也要补", got)
	}
	for _, path := range privatePaths() {
		fewer := slices.DeleteFunc(slices.Clone(adult), func(p string) bool { return p == path })
		if len(fewer) != len(adult)-1 {
			t.Errorf("默认配置里没有单列 %s", path)
		}
		if got := openPaths(public, fewer); !slices.Equal(got, []string{path}) {
			t.Errorf("少了 %s 时应只报它, 实际 %v", path, got)
		}
	}
	if got := openPaths(public, nil); !slices.Equal(got, privatePaths()) {
		t.Errorf("一条都没配时应全报, 实际 %v", got)
	}
	// 公开名单先判断: 私密路径同时落进公开前缀时, 权限前缀不起作用
	if got := openPaths([]string{"/api/v2/browse"}, adult); !slices.ContainsFunc(got, func(p string) bool { return p == "/api/v2/browse/av" }) {
		t.Errorf("公开前缀盖住了私密路径也该报, 实际 %v", got)
	}
}

// 契约里每一条写着私密类型名的路径都在 privatePaths 之下: 换了别的写法 (如 /private/av/…) 前缀就拦不到了。
func TestContractPathsUnderPrivatePaths(t *testing.T) {
	names := map[string]bool{}
	for _, k := range mediatype.Private() {
		names[k.PublicName], names[k.Name] = true, true
	}
	checked := 0
	for _, contract := range []string{"gateway.yaml", "gateway-v2.yaml"} {
		text, err := os.ReadFile("../../../api/openapi/" + contract)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?m)^  (/api/\S+):$`).FindAllStringSubmatch(string(text), -1) {
			path := m[1]
			if !slices.ContainsFunc(strings.Split(path, "/"), func(segment string) bool { return names[segment] }) {
				continue
			}
			checked++
			if !slices.ContainsFunc(privatePaths(), func(r string) bool { return path == r || strings.HasPrefix(path, r+"/") }) {
				t.Errorf("%s 不在 %v 任何一条之下, 权限前缀拦不到它", path, privatePaths())
			}
		}
	}
	if checked < 14 {
		t.Fatalf("只核对了 %d 条路径, 读契约的方式可能失灵了", checked)
	}
}
