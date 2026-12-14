package favorite

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/pkg/identity"
)

// 评分的三个 handler。规则 (可打分类型 / 星数范围) 在 RatingService, 这里只做身份提取与错误映射:
//   - 参数错误 (ErrNotRateable / ErrStarsOutOfRange / errMediaIDRequired / ErrTooManyRatingIDs) → CodeInvalidArgument (400)
//   - metadata 缺 user_id → CodeUnauthenticated (401)
//   - DB 错误 → CodeInternal (500; 请求已取消 / 超时另分, 见 pkg/rpcerror)

func (a *API) SetRating(ctx context.Context, req *connect.Request[favoritev1.SetRatingRequest]) (*connect.Response[favoritev1.SetRatingResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	res, err := a.ratings.SetRating(ctx, userID, req.Msg.GetMediaType(), req.Msg.GetMediaId(), req.Msg.GetStars())
	if err != nil {
		return nil, ratingErr(ctx, err)
	}
	return connect.NewResponse(&favoritev1.SetRatingResponse{Stars: res.Stars, Unchanged: res.Unchanged}), nil
}

func (a *API) ClearRating(ctx context.Context, req *connect.Request[favoritev1.ClearRatingRequest]) (*connect.Response[favoritev1.ClearRatingResponse], error) {
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	notRated, err := a.ratings.ClearRating(ctx, userID, req.Msg.GetMediaType(), req.Msg.GetMediaId())
	if err != nil {
		return nil, ratingErr(ctx, err)
	}
	return connect.NewResponse(&favoritev1.ClearRatingResponse{NotRated: notRated}), nil
}

func (a *API) CheckRatings(ctx context.Context, req *connect.Request[favoritev1.CheckRatingsRequest]) (*connect.Response[favoritev1.CheckRatingsResponse], error) {
	// 访客, 或不可打分的类型: 只回答「这个类型能不能打分」(与人无关), ⛔ 不报错、不查库 ——
	// 作品页给访客也显示评分控件 (点了去登录), 与 Check 的 favoritable 同一个模式。
	mt := req.Msg.GetMediaType()
	if !IsRateable(mt) || !identity.HasUser(req.Header()) {
		return connect.NewResponse(&favoritev1.CheckRatingsResponse{Rateable: IsRateable(mt), Ratings: []*favoritev1.MediaRating{}, Levels: ratingLevelsOf(mt)}), nil
	}
	userID, err := extractUserID(req)
	if err != nil {
		return nil, err
	}
	rows, err := a.ratings.CheckRatings(ctx, userID, mt, req.Msg.GetMediaIds())
	if err != nil {
		return nil, ratingErr(ctx, err)
	}
	out := make([]*favoritev1.MediaRating, 0, len(rows))
	for _, r := range rows {
		out = append(out, &favoritev1.MediaRating{MediaId: r.MediaID, Stars: r.Stars})
	}
	return connect.NewResponse(&favoritev1.CheckRatingsResponse{Rateable: true, Ratings: out, Levels: ratingLevelsOf(mt)}), nil
}

// ratingLevelsOf 这个类型的评分档位 (proto 形状); 不可打分的类型为空。档位规则在 RatingLevels。
func ratingLevelsOf(mt string) []*favoritev1.RatingLevel {
	if !IsRateable(mt) {
		return []*favoritev1.RatingLevel{}
	}
	levels := RatingLevels()
	out := make([]*favoritev1.RatingLevel, 0, len(levels))
	for _, l := range levels {
		out = append(out, &favoritev1.RatingLevel{Stars: l.Stars, NotRecommended: l.NotRecommended})
	}
	return out
}

// ratingErr 业务层的参数错误 → invalid_argument (按 sentinel 判断, ⛔ 不比对文案); 其余按内部错误。
func ratingErr(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrNotRateable), errors.Is(err, ErrStarsOutOfRange),
		errors.Is(err, errMediaIDRequired), errors.Is(err, ErrTooManyRatingIDs):
		return invalidArg(err)
	}
	return internalErr(ctx, err)
}
