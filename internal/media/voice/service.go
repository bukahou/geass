package voice

import (
	"context"
	"strings"

	"github.com/bukahou/geass/internal/media/shared"
)

// VoiceDetail 详情视图: 主体 + 播放 URL + tag IDs。
type VoiceDetail struct {
	*Voice
	URL    string
	TagIDs []int64
}

type Page struct {
	Items    []*Voice
	Total    int64
	Page     int
	PageSize int
}

// Service 是 voice 资源的业务层接口。
type Service interface {
	GetByID(ctx context.Context, id int64) (*VoiceDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Voice, error)
	ListByOrder(ctx context.Context, orderBy OrderField, voiceType string, page, pageSize int) (*Page, error)
	ListBySeries(ctx context.Context, series string, page, pageSize int) (*Page, error)
	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByTags(ctx context.Context, tagIDs []int64, voiceType string, page, pageSize int) (*Page, error)
	ListUsedTagCounts(ctx context.Context, voiceType string, limit int) ([]shared.TagCount, error)
}

type service struct {
	repo       Repository
	urlBuilder *shared.URLBuilder
}

func NewService(repo Repository, urlBuilder *shared.URLBuilder) Service {
	return &service{repo: repo, urlBuilder: urlBuilder}
}

func (s *service) GetByID(ctx context.Context, id int64) (*VoiceDetail, error) {
	v, err := s.repo.GetByID(ctx, id)
	if err != nil || v == nil {
		return nil, err
	}
	tagIDs, err := s.repo.ListTagIDsByVoiceID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &VoiceDetail{Voice: v, URL: s.buildURL(v), TagIDs: tagIDs}, nil
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Voice, error) {
	return s.repo.ListByIDs(ctx, ids)
}

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, voiceType string, page, pageSize int) (*Page, error) {
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, voiceType, offset, limit)
	})
}

func (s *service) ListBySeries(ctx context.Context, series string, page, pageSize int) (*Page, error) {
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.ListBySeries(ctx, series, offset, limit)
	})
}

func (s *service) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error) {
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.SearchByKeyword(ctx, keyword, offset, limit)
	})
}

func (s *service) ListByTags(ctx context.Context, tagIDs []int64, voiceType string, page, pageSize int) (*Page, error) {
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.ListByTagIDs(ctx, tagIDs, voiceType, offset, limit)
	})
}

func (s *service) ListUsedTagCounts(ctx context.Context, voiceType string, limit int) ([]shared.TagCount, error) {
	return s.repo.ListUsedTagCounts(ctx, voiceType, limit)
}

// buildURL 单集型。
//
// ⚠️ 只认 hls: BuildSingleEpisodeURL 对非 hls 会拼出 01.mp4, 而音声的 mp3 没有
// 约定过文件名 —— 给一个猜出来的地址比不给更难排查 (点了没声音而不是没有播放按钮)。
// 目前库里全部是 hls; 出现 mp3 时要先定文件名约定再改这里。
func (s *service) buildURL(v *Voice) string {
	if !strings.EqualFold(v.MediaFormat, "hls") {
		return ""
	}
	return s.urlBuilder.BuildSingleEpisodeURL(v.MediaFolder, v.MediaFormat)
}

type listFn func(ctx context.Context, offset, limit int) ([]*Voice, int64, error)

func paginate(ctx context.Context, page, pageSize int, fn listFn) (*Page, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	items, total, err := fn(ctx, (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, err
	}
	return &Page{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}
