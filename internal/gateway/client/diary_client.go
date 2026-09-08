// diary_client.go: gateway BFF 调 diary 服务的 Connect client。
package client

import (
	"time"

	otelx "github.com/bukahou/geass/pkg/otel"

	"github.com/bukahou/geass/gen/diary/v1/diaryv1connect"
)

// NewDiaryClient 构造 diary 下游 client。
func NewDiaryClient(baseURL string) diaryv1connect.DiaryServiceClient {
	return diaryv1connect.NewDiaryServiceClient(otelx.NewHTTPClient(10*time.Second), baseURL)
}
