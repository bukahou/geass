// handler.go: tag BFF 的 api 层。实现 StrictServerInterface 的 ListTags。
package tag

import (
	"github.com/bukahou/geass-v3/internal/gateway/client"
)

type Handler struct {
	svc *Service
}

func NewHandler(media *client.MediaClients) *Handler {
	return &Handler{svc: NewService(media)}
}
