// service.go: tag BFF 编排层。按是否给 type 分发到 ListByType / ListAll。
package tag

import (
	"context"
	"log/slog"

	tagv1 "github.com/bukahou/geass-go/gen/media/tag/v1"
	"github.com/bukahou/geass-go/internal/gateway/client"
)

type Service struct {
	media  *client.MediaClients
	logger *slog.Logger
}

func NewService(media *client.MediaClients, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{media: media, logger: logger}
}

// List 取标签: 给定 tagType 则按资源过滤 (ListByType), 否则全部 (ListAll)。
func (s *Service) List(ctx context.Context, tagType *string) ([]*tagv1.Tag, error) {
	if tagType != nil && *tagType != "" {
		resp, err := s.media.Tag.ListByType(ctx, client.NewMediaRequest(ctx, &tagv1.ListByTypeRequest{TagType: *tagType}))
		if err != nil {
			return nil, err
		}
		return resp.Msg.Items, nil
	}
	resp, err := s.media.Tag.ListAll(ctx, client.NewMediaRequest(ctx, &tagv1.ListAllRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Items, nil
}
