// Package gateway 实现反向代理路由器: 按 Connect path 的 service 前缀路由到 5 个下游。
//
// 路径风格 (Connect 标准):
//
//	POST /auth.v1.AuthService/Sign        → auth 服务 (9000)
//	POST /user.v1.AuthService/Login       → user 服务 (9001)
//	POST /user.v1.UserService/GetInfo     → user 服务 (9001)
//	POST /media.anime.v1.AnimeService/... → media 服务 (9002)
//	POST /media.tag.v1.TagService/...     → media 服务 (9002, tag 在 media 进程内)
//	POST /history.v1.HistoryService/...   → history 服务 (9003)
//	POST /favorite.v1.FavoriteService/... → favorite 服务 (9004)
//
// 设计:
//   - httputil.ReverseProxy 透明转发, body / header 原样传递
//   - 不解析 proto, 不感知具体 RPC 方法
//   - middleware 已注入 X-User-Id 等 header, 自动跟着转发到下游
//   - 加新 RPC 0 改动 gateway (前端用 generated Connect client 直接调命中前缀)
package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// Routes 是下游路由表 (path 前缀 → 后端 URL)。
//
// 注意前缀顺序敏感: "auth.v1.AuthService." 必须在 "auth." 之前,
// 但当前没有 "auth." 单独前缀, 所以顺序无关。
// 维护者加新下游时按"长前缀优先" 规则补充。
type Routes struct {
	AuthURL     string
	UserURL     string
	MediaURL    string
	HistoryURL  string
	FavoriteURL string
}

// ErrNoRoute path 不匹配任何下游 service (前端调错 path)。
var ErrNoRoute = errors.New("no downstream for path")

// resolveBackend 把 Connect path 解析成下游 URL。
//
// 输入 path: "/auth.v1.AuthService/Sign"
// 输出: "http://localhost:9000" + nil
func (r Routes) resolveBackend(path string) (string, error) {
	p := strings.TrimPrefix(path, "/")

	switch {
	case strings.HasPrefix(p, "auth.v1.AuthService."), strings.HasPrefix(p, "auth.v1.AuthService/"):
		return r.AuthURL, nil
	case strings.HasPrefix(p, "user.v1."): // AuthService + UserService 都在 user 进程
		return r.UserURL, nil
	case strings.HasPrefix(p, "media."): // 5 资源 + tag 都在 media 进程
		return r.MediaURL, nil
	case strings.HasPrefix(p, "history.v1."):
		return r.HistoryURL, nil
	case strings.HasPrefix(p, "favorite.v1."):
		return r.FavoriteURL, nil
	default:
		return "", fmt.Errorf("%w: %s", ErrNoRoute, path)
	}
}

// NewHandler 构造 gateway 反向代理 HTTP handler。
//
// 每个请求:
//  1. 按 path 解析下游 URL
//  2. httputil.ReverseProxy 透明转发 (header + body 原样)
//  3. 404 if no route
func NewHandler(routes Routes) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backend, err := routes.resolveBackend(r.URL.Path)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"not_found","message":"路径未匹配任何下游服务"}`))
			return
		}

		target, err := url.Parse(backend)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"下游地址解析失败"}`))
			return
		}

		// httputil.ReverseProxy: 把 r 改造成发往 target 的请求
		proxy := &httputil.ReverseProxy{
			Director: func(req *http.Request) {
				req.URL.Scheme = target.Scheme
				req.URL.Host = target.Host
				req.Host = target.Host
				// path 保持原样 (Connect path 是 /xxx.Service/Method, 下游直接用)
				// header 保持原样 (含 middleware 注入的 X-User-Id 等)
			},
		}

		proxy.ServeHTTP(w, r)
	})
}
