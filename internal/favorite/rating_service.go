package favorite

import (
	"context"
	"errors"
	"fmt"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 评分的参数错误 (API 层一律映射成 invalid_argument)。
var (
	ErrNotRateable      = errors.New("这个类型不能打分")
	ErrStarsOutOfRange  = fmt.Errorf("评分必须是 %d–%d 的整数", MinStars, MaxStars)
	ErrTooManyRatingIDs = fmt.Errorf("一次最多查 %d 个作品的评分", maxRatingCheckIDs)
)

// maxRatingCheckIDs CheckRatings 一次最多查多少个作品: id 拼进 SQL 的 IN 列表, 无上限的批量入口会拖垮库。
const maxRatingCheckIDs = 200

// RatingResult 是 SetRating 的结果。
type RatingResult struct {
	Stars int32
	// Unchanged 调用前就是这个分数, 这次没有改动。幂等: 这种情况同样回成功, ⛔ 不靠报错传递「没有改动」。
	Unchanged bool
}

// RatingService 是评分的业务层: 可打分类型、星数范围等规则都在这里校验。
type RatingService interface {
	SetRating(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, stars int32) (*RatingResult, error)
	// ClearRating 返回 notRated=true 表示本来就没有评分 (幂等, 同样成功)。
	ClearRating(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (notRated bool, err error)
	// CheckRatings 取 mediaIDs 中打过分的那些; 不可打分的类型返回空 (不查库)。
	CheckRatings(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*Rating, error)
	// ListRatingsOfType 某类型里打过分的全部作品; 不可打分的类型返回空 (不查库); 超过 maxMarksOfType 条 → ErrTooManyMarks。
	ListRatingsOfType(ctx context.Context, userID binuuid.ID, mediaType string) ([]*Rating, error)
}

type ratingService struct {
	repo RatingRepository
}

// NewRatingService 构造评分业务层。
func NewRatingService(repo RatingRepository) RatingService {
	return &ratingService{repo: repo}
}

func (s *ratingService) SetRating(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, stars int32) (*RatingResult, error) {
	if err := checkRatingTarget(mediaType, mediaID); err != nil {
		return nil, err
	}
	if stars < MinStars || stars > MaxStars {
		return nil, ErrStarsOutOfRange
	}
	changed, err := s.repo.UpsertRating(ctx, &Rating{UserID: userID, MediaType: mediaType, MediaID: mediaID, Stars: stars})
	if err != nil {
		return nil, err
	}
	return &RatingResult{Stars: stars, Unchanged: !changed}, nil
}

func (s *ratingService) ClearRating(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (bool, error) {
	if err := checkRatingTarget(mediaType, mediaID); err != nil {
		return false, err
	}
	rows, err := s.repo.DeleteRating(ctx, userID, mediaType, mediaID)
	if err != nil {
		return false, err
	}
	return rows == 0, nil
}

func (s *ratingService) CheckRatings(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*Rating, error) {
	if len(mediaIDs) > maxRatingCheckIDs {
		return nil, ErrTooManyRatingIDs
	}
	// 不可打分的类型不可能有评分 (SetRating 挡在写入前), ⛔ 不为一个必然的空集查库
	if !IsRateable(mediaType) || len(mediaIDs) == 0 {
		return []*Rating{}, nil
	}
	return s.repo.SelectRatings(ctx, userID, mediaType, mediaIDs)
}

func (s *ratingService) ListRatingsOfType(ctx context.Context, userID binuuid.ID, mediaType string) ([]*Rating, error) {
	if !IsRateable(mediaType) {
		return []*Rating{}, nil
	}
	rows, err := s.repo.ListRatingsByType(ctx, userID, mediaType, maxMarksOfType+1)
	if err != nil {
		return nil, err
	}
	if len(rows) > maxMarksOfType {
		return nil, ErrTooManyMarks
	}
	return rows, nil
}

// checkRatingTarget 写入口的共同校验: 类型可打分、作品 id 为正 (缺字段落成 0 ⇒ 拒绝, ⛔ 不按零值写库)。
func checkRatingTarget(mediaType string, mediaID int64) error {
	if !IsRateable(mediaType) {
		return ErrNotRateable
	}
	if mediaID <= 0 {
		return errMediaIDRequired
	}
	return nil
}
