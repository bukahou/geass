// Package testroutes 收着全部测试接口: 故意出错、故意变慢之类, 用来验证可观测性, 不是业务功能。
//
// 与业务接口的分界:
//   - 代码: 每个测试接口一个子包, 只在 testRoutes 里登记一行; 业务包不得 import 这里
//   - 地址: 一律在 /debug/ 下, 不进 OpenAPI 契约, 不经 /api/ 的 CORS 与验签
//   - 开关: 只有一个 (网关配置 TestRoutesEnabled), 默认关; 关着时这些路径都是 404
//
// 因为不经验签, ⛔ 测试接口不得读写业务数据, 不得返回真实用户或作品的信息。
package testroutes

import (
	"net/http"
	"strings"

	"github.com/bukahou/geass/internal/gateway/testroutes/panicprobe"
)

// PathPrefix 测试接口的地址前缀, 监控与日志按它与业务接口区分。
const PathPrefix = "/debug/"

// testRoute 一个测试接口。
type testRoute struct {
	Path    string
	Handler http.Handler
}

// testRoutes 是全部测试接口, 新加的在这里登记一行。
func testRoutes() []testRoute {
	return []testRoute{
		{Path: panicprobe.Path, Handler: panicprobe.Handler()},
	}
}

// RegisterIfEnabled 只在 enabled 时把测试接口挂到网关的顶层 mux 上, 返回挂了哪些路径。
func RegisterIfEnabled(mux *http.ServeMux, enabled bool) []string {
	if !enabled {
		return nil
	}
	return register(mux, testRoutes())
}

func register(mux *http.ServeMux, routes []testRoute) []string {
	paths := make([]string, 0, len(routes))
	for _, r := range routes {
		if !strings.HasPrefix(r.Path, PathPrefix) {
			panic("测试接口必须在 " + PathPrefix + " 下: " + r.Path) // 只在启动时可能发生
		}
		mux.Handle(r.Path, r.Handler)
		paths = append(paths, r.Path)
	}
	return paths
}
