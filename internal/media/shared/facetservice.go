package shared

import (
	"context"
	"errors"

	"connectrpc.com/connect"
)

// 维度统计的通用流程: 五个私密类型的 service 都委托这里, 各自只给仓储与列描述。

// FacetWorksReader 取维度统计素材的仓储能力。
type FacetWorksReader interface {
	ListFacetWorks(ctx context.Context, dim FacetDim) ([]FacetWork, error)
}

// FacetStats 维度取值 + 作品数 + 配图 (完整 URL)。规则与顺序见 AggregateFacetStats; 系列维度另带最新三卷的封面。
func FacetStats(ctx context.Context, r FacetWorksReader, cols map[FacetDim]DimColumn, dim FacetDim, keyword string, limit int, order FacetOrder, b *URLBuilder) ([]FacetStat, error) {
	col, err := DimColumnOf(cols, dim)
	if err != nil {
		return nil, err
	}
	works, err := r.ListFacetWorks(ctx, dim)
	if err != nil {
		return nil, err
	}
	return FacetStatImagesToURLs(AggregateFacetStats(works, col, dim == DimSeries, keyword, limit, order), b), nil
}

// SummaryReader 取维度页说明素材的仓储能力。
type SummaryReader interface {
	ListSummaryWorks(ctx context.Context, dim FacetDim, value string) ([]SummaryWork, error)
	// ListSummaryWorksByTags 题材维度: 同时含全部 tagIDs 的作品 (条件与 ListByTags 相同)。
	ListSummaryWorksByTags(ctx context.Context, tagIDs []int64) ([]SummaryWork, error)
	// TagCountsOfIDs 这些作品身上的标签 + 作品数 (count DESC, tag_id ASC), exclude 里的不计。
	TagCountsOfIDs(ctx context.Context, ids, exclude []int64, limit int) ([]TagCount, error)
}

// SummaryQuery 要说明的是哪个维度取值: 列维度看 Value, 题材维度 (DimTag) 看 TagIDs (同时含全部 = AND)。
type SummaryQuery struct {
	Dim    FacetDim
	Value  string
	TagIDs []int64
}

// FacetSummaryOf 维度取值的说明: 作品集合按 ListBy<维度> 的条件取, 再一次聚合标签 (共两条 SQL)。
//
//   - 维度本身是厂牌 / 工作室时不给「常在的厂牌」。
//   - 题材维度: 作品集合与 ListByTags 同一条件; 给常在的厂牌 / 制作 / 工作室, 不给一起出演 (不是人名维度);
//     「这些作品里的题材」不含维度本身那几个。
func FacetSummaryOf(ctx context.Context, r SummaryReader, cols map[FacetDim]DimColumn, q SummaryQuery, castSep string) (FacetSummary, error) {
	var (
		works   []SummaryWork
		col     DimColumn
		exclude []int64
		err     error
	)
	if q.Dim == DimTag {
		if len(q.TagIDs) == 0 {
			return FacetSummary{}, ErrTagIDsRequired
		}
		works, err = r.ListSummaryWorksByTags(ctx, q.TagIDs)
		exclude = q.TagIDs
	} else {
		if col, err = DimColumnOf(cols, q.Dim); err != nil {
			return FacetSummary{}, err
		}
		works, err = r.ListSummaryWorks(ctx, q.Dim, q.Value)
	}
	if err != nil {
		return FacetSummary{}, err
	}
	s := Summarize(works, col, castSep, q.Value, q.Dim != DimMaker && q.Dim != DimStudio)
	if s.Tags, err = r.TagCountsOfIDs(ctx, SummaryWorkIDs(works), exclude, SummaryTagMax); err != nil {
		return FacetSummary{}, err
	}
	return s, nil
}

// TagPickReader 取「标签 + 作品数 + 挑中的作品 id」的仓储能力。
type TagPickReader interface {
	ListUsedTagCountsWithPick(ctx context.Context, limit int) ([]TagCountPick, error)
}

// TagCountsWithImages 在用标签 + 作品数 + 配图: 先挑出每个标签的那部作品, 再一次取回这些作品定图
// (imagesOf 由各 service 给, 规则是它们自己的「第一张剧照, 没有就封面」)。共两条 SQL, ⛔ 不按标签逐个回库。
func TagCountsWithImages(ctx context.Context, r TagPickReader, limit int, imagesOf func(ctx context.Context, ids []int64) (map[int64]string, error)) ([]TagCountImage, error) {
	rows, err := r.ListUsedTagCountsWithPick(ctx, limit)
	if err != nil {
		return nil, err
	}
	images, err := imagesOf(ctx, TagPickIDs(rows))
	if err != nil {
		return nil, err
	}
	return TagPicksToImages(rows, images), nil
}

// FacetRPCError 维度统计 RPC 的错误映射: 不支持的维度 / 不认识的顺序 → InvalidArgument, 其余交给 internal。
func FacetRPCError(ctx context.Context, err error, internal func(context.Context, error) error) error {
	if errors.Is(err, ErrDimUnsupported) || errors.Is(err, ErrTagIDsRequired) || errors.Is(err, ErrFacetOrderUnknown) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return internal(ctx, err)
}
