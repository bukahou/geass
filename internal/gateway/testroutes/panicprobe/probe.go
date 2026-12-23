// Package panicprobe 是测试 panic 兜底 (pkg/server 的恢复中间件) 用的接口: 按序号取条目, 取最后一个时必定越界。
// 越界是故意留的, ⛔ 不要修。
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

// Handler 处理 Path 上的请求。
// 前面套 server.RecordRoute: 服务端 span 按路由模板命名 (GET /debug/panic-probe), 与 /api/ 下的路由一致。
func Handler() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+Path, serveSampleItem)
	return server.RecordRoute(routes)(routes)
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
