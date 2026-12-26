package favorite

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
)

// maxMarksOfType ListMarks 收藏与评分各最多给几条: 一类的全部标记一次读进内存, 要有上限 (音声全库不到一千集)。
const maxMarksOfType = 5000

// ErrTooManyMarks 某类型的收藏或评分超过 maxMarksOfType 条。
var ErrTooManyMarks = fmt.Errorf("这一类的收藏或评分超过 %d 条, 不能一次全部给出", maxMarksOfType)

// ListFavoritableTypes 能收藏的类型 (validMediaTypes)。与人无关, 不需要调用者。
func (a *API) ListFavoritableTypes(context.Context, *connect.Request[favoritev1.ListFavoritableTypesRequest]) (*connect.Response[favoritev1.ListFavoritableTypesResponse], error) {
	return connect.NewResponse(&favoritev1.ListFavoritableTypesResponse{MediaTypes: slices.Sorted(maps.Keys(validMediaTypes))}), nil
}

// ListMarks 调用者在一个类型里的全部收藏与评分 (library 的组合筛选用)。
//   - 缺调用者 → unauthenticated; 类型不在白名单 → invalid_argument
//   - 超过上限 → resource_exhausted (⛔ 不截断: 截掉的会被调用方当成没收藏 / 没打分)
func (a *API) ListMarks(ctx context.Context, req *connect.Request[favoritev1.ListMarksRequest]) (*connect.Response[favoritev1.ListMarksResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	mt := req.Msg.GetMediaType()
	if !IsValidMediaType(mt) {
		return nil, invalidArg(fmt.Errorf("mediaType '%s' 不在白名单", mt))
	}
	ids, err := a.svc.ListIDsOfType(ctx, userID, mt)
	if err != nil {
		return nil, marksErr(ctx, err)
	}
	rows, err := a.ratings.ListRatingsOfType(ctx, userID, mt)
	if err != nil {
		return nil, marksErr(ctx, err)
	}
	ratings := make([]*favoritev1.MediaRating, 0, len(rows))
	for _, r := range rows {
		ratings = append(ratings, &favoritev1.MediaRating{MediaId: r.MediaID, Stars: r.Stars})
	}
	return connect.NewResponse(&favoritev1.ListMarksResponse{FavoritedIds: ids, Ratings: ratings, Rateable: IsRateable(mt), Levels: ratingLevelsOf(mt)}), nil
}

func marksErr(ctx context.Context, err error) error {
	if errors.Is(err, ErrTooManyMarks) {
		return connect.NewError(connect.CodeResourceExhausted, err)
	}
	return internalErr(ctx, err)
}
