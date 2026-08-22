// history_client.go: gateway BFF 调 history 服务的 Connect client。
package client

import (
	"time"

	otelx "github.com/bukahou/geass-v3/pkg/otel"

	"github.com/bukahou/geass-v3/gen/history/v1/historyv1connect"
)

// NewHistoryClient 构造 history 下游 client。
func NewHistoryClient(baseURL string) historyv1connect.HistoryServiceClient {
	return historyv1connect.NewHistoryServiceClient(otelx.NewHTTPClient(10*time.Second), baseURL)
}
