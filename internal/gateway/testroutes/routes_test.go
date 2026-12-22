package testroutes

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func statusOf(mux *http.ServeMux, path string) int {
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

// 关着时每个测试接口都是 404, 与不存在的路径一样; 打开后都挂上了 (不带参数时回 400, 说明到了处理函数)。
func TestRegisterIfEnabled(t *testing.T) {
	off, on := http.NewServeMux(), http.NewServeMux()
	if paths := RegisterIfEnabled(off, false); len(paths) != 0 {
		t.Errorf("关着时不该挂任何路径, 实际 %v", paths)
	}
	paths := RegisterIfEnabled(on, true)
	if len(paths) != len(testRoutes()) || len(paths) == 0 {
		t.Fatalf("应挂 %d 个, 实际 %v", len(testRoutes()), paths)
	}
	for _, p := range paths {
		if got := statusOf(off, p); got != http.StatusNotFound {
			t.Errorf("关着时 %s 应 404, 实际 %d", p, got)
		}
		if got := statusOf(on, p); got == http.StatusNotFound {
			t.Errorf("打开后 %s 不该是 404", p)
		}
	}
}

// 登记了 /debug/ 之外的地址 → 启动时就失败, 不会混进业务接口。
func TestRegister_地址不在前缀下时拒绝(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("地址不在 " + PathPrefix + " 下应当拒绝")
		}
	}()
	register(http.NewServeMux(), []testRoute{{Path: "/api/v2/slow", Handler: http.NotFoundHandler()}})
}

// 只有网关的 main 能用测试接口: 业务包 import 了它, 测试代码就混进正常功能里了。
func TestOnlyGatewayMainImportsTestRoutes(t *testing.T) {
	const self = "github.com/bukahou/geass/internal/gateway/testroutes"
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}: {{join .Imports \" \"}}", "github.com/bukahou/geass/...").Output()
	if err != nil {
		t.Fatalf("列出包失败: %v", err)
	}
	importers := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, imports, _ := strings.Cut(line, ": ")
		if strings.HasPrefix(pkg, self) {
			continue
		}
		for _, dep := range strings.Fields(imports) {
			if dep != self && !strings.HasPrefix(dep, self+"/") {
				continue
			}
			importers++
			if pkg != "github.com/bukahou/geass/cmd/gateway" {
				t.Errorf("%s 不该 import %s", pkg, dep)
			}
		}
	}
	if importers == 0 {
		t.Fatal("对照失效: 至少 cmd/gateway 应当 import 测试接口")
	}
}
