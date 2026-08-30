// admin_client.go 是 gateway BFF 调 admin 服务 (管理后台 CQRS 读侧) 的 Connect client。
package client

import (
	"time"

	otelx "github.com/bukahou/geass-v3/pkg/otel"

	"github.com/bukahou/geass-v3/gen/admin/v1/adminv1connect"
)

// NewAdminClient 构造 admin 下游 client。
//
// 超时给 15s (其余下游是 10s): 分析查询是跨表聚合, 天然比单表 CRUD 慢,
// 且它只服务管理员一个人 —— 宁可慢一点也别把大盘查询掐断。
func NewAdminClient(baseURL string) adminv1connect.AdminServiceClient {
	return adminv1connect.NewAdminServiceClient(otelx.NewHTTPClient(15*time.Second), baseURL)
}
