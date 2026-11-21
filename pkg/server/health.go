package server

import (
	"net/http"
	"strings"

	"connectrpc.com/grpchealth"
)

// withHealth 在观测包装之外挂健康检查, 所有服务经 Run 自动获得, 各服务不再各写一份:
//
//	/grpc.health.v1.Health/*  标准 gRPC 健康协议 —— K8s 原生 grpc 探针直接打 (h2c)
//	GET /health                给只会发 HTTP GET 的外部监控
//
// 两者回答的都只是「这个进程此刻能处理请求」: 进程卡死时探针失败 → 重启 / 摘流量。
// ⛔ 刻意不查数据库等下游: TiDB 一抖, 所有副本会同时变成未就绪、一起被摘流量,
// 「部分请求报错」被放大成「整站 503 直到恢复」。下游故障交给错误率告警。
//
// 放在 withTracing / withAccessLog 外层: 探针每几秒一次, 不产生 span 与访问日志。
func withHealth(next http.Handler) http.Handler {
	grpcPath, grpcHealth := grpchealth.NewHandler(grpchealth.NewStaticChecker())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, grpcPath):
			grpcHealth.ServeHTTP(w, r)
		case r.URL.Path == healthPath && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		default:
			next.ServeHTTP(w, r)
		}
	})
}
