package config

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// 各张前缀表的默认值里, 每一条底下都要有契约写着的接口; 没有接口的前缀是下线时没摘干净的。
func TestDefaultPrefixes_底下都有接口(t *testing.T) {
	setSwitches(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	// 由第三方登录送浏览器回来 (两条各一个), 契约里只在说明中写着
	paths := []string{"/api/auth/oidc/callback", "/api/auth/federation/google/callback"}
	for _, contract := range []string{"gateway.yaml", "gateway-v2.yaml"} {
		text, err := os.ReadFile("../../../api/openapi/" + contract)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?m)^  (/api/\S+):$`).FindAllStringSubmatch(string(text), -1) {
			paths = append(paths, m[1])
		}
	}
	if len(paths) < 90 {
		t.Fatalf("只读到 %d 条路径, 读契约的方式可能失灵了", len(paths))
	}
	for name, prefixes := range map[string][]string{
		"公开": cfg.RESTPublicPrefixList(), "公开的精确路径": cfg.RESTPublicPathList(), "要权限": cfg.RESTRolePrefixList(),
		"可选登录": cfg.RESTOptionalAuthPrefixList(), "后台": cfg.RESTAdminPrefixList(),
	} {
		for _, prefix := range prefixes {
			// {mediaType} 这样的参数段能填任何类型, 所以带参数的路径不能证明某个类型自己的前缀还有用
			if !slices.ContainsFunc(paths, func(p string) bool { return p == prefix || strings.HasPrefix(p, prefix+"/") }) {
				t.Errorf("%s前缀 %s 底下没有接口", name, prefix)
			}
		}
	}
}
