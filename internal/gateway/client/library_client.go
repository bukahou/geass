// library_client.go: gateway BFF 调 library 服务的 Connect client。
package client

import (
	"time"

	otelx "github.com/bukahou/geass/pkg/otel"

	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
)

// NewLibraryClient 构造 library 下游 client。
func NewLibraryClient(baseURL string) libraryv1connect.LibraryServiceClient {
	return libraryv1connect.NewLibraryServiceClient(otelx.NewHTTPClient(10*time.Second), baseURL)
}
