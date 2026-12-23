package voice

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/namelist"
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
	// TotalCounts Total 按类型拆开; 只有 ListAuthorOthers 给 (其余为 nil)。
	TotalCounts TypeCounts
}

// Service 是 voice 资源的业务层接口。
type Service interface {
	GetByID(ctx context.Context, id int64) (*VoiceDetail, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Voice, error)
	ListByOrder(ctx context.Context, orderBy OrderField, f ListFilter, page, pageSize int) (*Page, error)
	// ListByOrder: f.Scope 不合法 → ErrInvalidScope。
	// ListBySeries / ListByAuthor: tagIDs 非空时再按标签 AND 筛。
	// ListBySeries 的 studio: 非 nil 按 (出品方, 系列名) 认系列, nil 只按系列名 (见 Repository.ListBySeries)。
	ListBySeries(ctx context.Context, series string, studio *string, tagIDs []int64, page, pageSize int) (*Page, error)
	ListByAuthor(ctx context.Context, author string, tagIDs []int64, page, pageSize int) (*Page, error)
	// ListAuthorOthers 这一集的作者们 (按「、」拆开, 任一位) 的其它音声, 不含本集与同系列 (出品方, 系列名) 各集; 没有这一集或没有作者 → 空页。
	ListAuthorOthers(ctx context.Context, id int64, page, pageSize int) (*Page, error)
	// ListSeries 成系列 (两集以上) 的系列清单与它的「出品方 · 季」分组, 见 summarizeSeries / groupSeries。
	// f.Scope 不合法 → ErrInvalidScope。
	ListSeries(ctx context.Context, f SeriesFilter) (*SeriesList, error)
	// ListStudios 出品方 → 季的清单与计数, 见 buildStudioList。
	ListStudios(ctx context.Context) (StudioList, error)
	// ListFacetStats / GetFacetSummary: 维度统计 (见 av 同名方法; 音声没有配图与年份)。
	// ListFacetStats 的 voiceType 非空时只数这一类的作品 (每集按自己的类型); 空串 = 全部。
	ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, voiceType string, order shared.FacetOrder) ([]shared.FacetStat, error)
	GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error)
	SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*Page, error)
	ListByTags(ctx context.Context, tagIDs []int64, voiceType string, page, pageSize int) (*Page, error)
	ListUsedTagCounts(ctx context.Context, voiceType string, limit int) ([]shared.TagCount, error)
	// ListCatalog 一类的全部各集的筛选素材与这一类的系列清单, 见 catalog.go。voiceType 空 → ErrCatalogVoiceType。
	ListCatalog(ctx context.Context, voiceType string) (*Catalog, error)
}

// SeriesList 系列清单: 平铺 (集数从多到少) 与按「出品方 · 季」分组的同一批系列。
type SeriesList struct {
	Items  []SeriesSummary
	Groups []SeriesGroup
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
	if err != nil {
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

func (s *service) ListByOrder(ctx context.Context, orderBy OrderField, f ListFilter, page, pageSize int) (*Page, error) {
	if err := f.Scope.Validate(); err != nil {
		return nil, err
	}
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.ListOrderBy(ctx, orderBy, f, offset, limit)
	})
}

func (s *service) ListBySeries(ctx context.Context, series string, studio *string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.ListBySeries(ctx, series, studio, tagIDs, offset, limit)
	})
}

func (s *service) ListAuthorOthers(ctx context.Context, id int64, page, pageSize int) (*Page, error) {
	nothing := func(context.Context, int, int) ([]*Voice, int64, error) { return []*Voice{}, 0, nil }
	v, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return paginate(ctx, page, pageSize, nothing) // 没有这一部 = 没有「这位作者的其它作品」, 空页而不是 404
	}
	if err != nil {
		return nil, err
	}
	names := namelist.Split(v.Author, dimColumns[shared.DimAuthor].Sep)
	if len(names) == 0 {
		return paginate(ctx, page, pageSize, nothing)
	}
	var counts TypeCounts
	p, err := paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		items, c, err := s.repo.ListByAnyAuthor(ctx, names, v.ID, SeriesKey{Studio: v.Studio, Series: v.Series}, offset, limit)
		counts = c
		return items, int64(c.total()), err
	})
	if err != nil {
		return nil, err
	}
	p.TotalCounts = counts
	return p, nil
}

func (s *service) ListByAuthor(ctx context.Context, author string, tagIDs []int64, page, pageSize int) (*Page, error) {
	return paginate(ctx, page, pageSize, func(ctx context.Context, offset, limit int) ([]*Voice, int64, error) {
		return s.repo.ListByAuthor(ctx, author, tagIDs, offset, limit)
	})
}

func (s *service) ListSeries(ctx context.Context, f SeriesFilter) (*SeriesList, error) {
	if err := f.Scope.Validate(); err != nil {
		return nil, err
	}
	eps, err := s.repo.ListSeriesEpisodes(ctx)
	if err != nil {
		return nil, err
	}
	works, err := s.repo.ListStudioSeasonCounts(ctx)
	if err != nil {
		return nil, err
	}
	items := summarizeSeries(eps, f)
	return &SeriesList{Items: items, Groups: groupSeries(items, works)}, nil
}

func (s *service) ListStudios(ctx context.Context) (StudioList, error) {
	eps, err := s.repo.ListSeriesEpisodes(ctx)
	if err != nil {
		return StudioList{}, err
	}
	works, err := s.repo.ListStudioSeasonCounts(ctx)
	if err != nil {
		return StudioList{}, err
	}
	return buildStudioList(works, summarizeSeries(eps, SeriesFilter{})), nil
}

func (s *service) ListFacetStats(ctx context.Context, dim shared.FacetDim, keyword string, limit int, voiceType string, order shared.FacetOrder) ([]shared.FacetStat, error) {
	return shared.FacetStats(ctx, facetWorksOfType{repo: s.repo, voiceType: voiceType}, dimColumns, dim, keyword, limit, order, s.urlBuilder)
}

// facetWorksOfType 把类型过滤绑进 shared 的统计流程 (那边的取素材接口只有 (ctx, dim))。
type facetWorksOfType struct {
	repo      Repository
	voiceType string
}

func (r facetWorksOfType) ListFacetWorks(ctx context.Context, dim shared.FacetDim) ([]shared.FacetWork, error) {
	return r.repo.ListFacetWorks(ctx, dim, r.voiceType)
}

func (s *service) GetFacetSummary(ctx context.Context, q shared.SummaryQuery) (shared.FacetSummary, error) {
	return shared.FacetSummaryOf(ctx, s.repo, dimColumns, q, summarySource.CastSep)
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
