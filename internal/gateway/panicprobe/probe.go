// Package panicprobe 是测试 panic 兜底 (pkg/server 的恢复中间件) 用的临时调试路由。
//
// ⛔ 删除前不得合进 main。删除 = 删掉本目录 + cmd/gateway/main.go 里挂载它的那一行 (及 import)。
//
// 与健康检查一样不进 OpenAPI 契约; 挂在 /api/ 之外, 不经 CORS 与验签。
package panicprobe

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/bukahou/geass/pkg/server"
)

// Path 是探针路由的路径。
const Path = "/debug/panic-probe"

// sampleItems 是探针按序号返回的条目。
var sampleItems = []string{"alpha", "beta", "gamma"}

// Register 把探针路由挂到网关的顶层 mux 上。
// 前面套 server.RecordRoute: 服务端 span 按路由模板命名 (GET /debug/panic-probe), 与 /api/ 下的路由一致。
func Register(mux *http.ServeMux) {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+Path, serveSampleItem)
	mux.Handle(Path, server.RecordRoute(routes)(routes))
}

// serveSampleItem GET /debug/panic-probe?n=<序号, 从 1 开始> → {"n":序号,"item":条目}。
func serveSampleItem(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil || n < 1 || n > len(sampleItems) {
		http.Error(w, "参数 n 应为 1 到 "+strconv.Itoa(len(sampleItems))+" 的整数", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"n": n, "item": itemAt(sampleItems, n)})
}

// itemAt 取第 n 个条目 (n 从 1 开始)。
func itemAt(items []string, n int) string {
	return items[n]
}
