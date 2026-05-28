// favorite_client.go: gateway BFF 调 favorite 服务的 Connect client。
package client

import (
	"net/http"
	"time"

	"github.com/bukahou/geass-go/gen/favorite/v1/favoritev1connect"
)

// NewFavoriteClient 构造 favorite 下游 client。
func NewFavoriteClient(baseURL string) favoritev1connect.FavoriteServiceClient {
	return favoritev1connect.NewFavoriteServiceClient(&http.Client{Timeout: 10 * time.Second}, baseURL)
}
