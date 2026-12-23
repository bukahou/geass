package favorite

import (
	"context"
	"errors"

	"gorm.io/gorm"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// FavoriteView 是带 enrich (mediaInfo) 的对外视图。
type FavoriteView struct {
	*Favorite
	MediaInfo *client.MediaInfo
	// MediaInfoFailed MediaInfo 缺失是因为这次没取到 (⛔ 不是作品已经不在库里)。
	MediaInfoFailed bool
}

// Page 是分页列表的统一返回结构。
type Page struct {
	Items    []*FavoriteView
	Total    int64
	Page     int
	PageSize int
}

// StatusResult 是 Add/Remove/Toggle/Check 的统一返回结构。
type StatusResult struct {
	// Status 取值: "added" / "removed" / "" (Check 不返 status)
	Status      string
	IsFavorited bool
	// Unchanged Add / Remove 专用: 调用前就已是目标状态 (已收藏 / 本来没收藏), 这次没有写库。
	// Add / Remove 是幂等的: 这种情况同样回成功, ⛔ 不靠报错传递「没有改动」。
	Unchanged bool
}

// Service 是 favorite 资源的业务层接口。
type Service interface {
	// List mediaTypes 为空 = 全部类型; 否则只查这几类 (数据库过滤, 分页准确)
	List(ctx context.Context, userID binuuid.ID, mediaTypes []string, page, pageSize int) (*Page, error)
	Add(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Remove(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Toggle(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Check(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	BatchCheck(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]int64, error)
	// ListIDsOfType 某类型里收藏了的全部作品 id; 超过 maxMarksOfType 个 → ErrTooManyMarks (⛔ 不截断)。
	ListIDsOfType(ctx context.Context, userID binuuid.ID, mediaType string) ([]int64, error)
}

type service struct {
	repo        Repository
	mediaClient client.MediaClient
}

func NewService(repo Repository, mediaClient client.MediaClient) Service {
	return &service{
		repo:        repo,
		mediaClient: mediaClient,
	}
}

// ============ List ============

func (s *service) List(ctx context.Context, userID binuuid.ID, mediaTypes []string, page, pageSize int) (*Page, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	// 单页上限: library 的「我的收藏」片单一次取 200, 网关每页 ≤ 50; 更大的请求按上限取, 不报错
	if pageSize > 200 {
		pageSize = 200
	}
	offset := (page - 1) * pageSize

	var items []*Favorite
	var total int64
	var err error

	if len(mediaTypes) == 0 {
		items, total, err = s.repo.ListByUserID(ctx, userID, offset, pageSize)
	} else {
		items, total, err = s.repo.ListByUserIDAndTypes(ctx, userID, mediaTypes, offset, pageSize)
	}
	if err != nil {
		return nil, err
	}

	views, err := s.enrichWithMediaInfo(ctx, items)
	if err != nil {
		return nil, err
	}

	result := &Page{
		Items:    views,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	return result, nil
}

// ============ Add / Remove / Toggle / Check ============

func (s *service) Add(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error) {
	favorited, err := s.repo.ExistsByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}
	if favorited {
		return &StatusResult{Status: "added", IsFavorited: true, Unchanged: true}, nil
	}

	f := &Favorite{
		UserID:    userID,
		MediaType: mediaType,
		MediaID:   mediaID,
	}
	if err := s.repo.Insert(ctx, f); err != nil {
		// 查完到写入之间被另一个请求抢先写进 (唯一键冲突) = 已经收藏, ⛔ 不是内部错误
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return &StatusResult{Status: "added", IsFavorited: true, Unchanged: true}, nil
		}
		return nil, err
	}

	result := &StatusResult{
		Status:      "added",
		IsFavorited: true,
	}
	return result, nil
}

func (s *service) Remove(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error) {
	rows, err := s.repo.Delete(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return &StatusResult{Status: "removed", IsFavorited: false, Unchanged: true}, nil
	}

	result := &StatusResult{
		Status:      "removed",
		IsFavorited: false,
	}
	return result, nil
}

func (s *service) Toggle(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error) {
	favorited, err := s.repo.ExistsByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}

	if favorited {
		// 已存在 → 删
		if _, err := s.repo.Delete(ctx, userID, mediaType, mediaID); err != nil {
			return nil, err
		}
		return &StatusResult{Status: "removed", IsFavorited: false}, nil
	}

	// 不存在 → 加
	f := &Favorite{
		UserID:    userID,
		MediaType: mediaType,
		MediaID:   mediaID,
	}
	// 唯一键冲突 = 并发的另一个请求刚收藏了它, 结果同样是「已收藏」
	if err := s.repo.Insert(ctx, f); err != nil && !errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, err
	}
	return &StatusResult{Status: "added", IsFavorited: true}, nil
}

func (s *service) Check(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error) {
	favorited, err := s.repo.ExistsByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}

	result := &StatusResult{
		IsFavorited: favorited,
	}
	return result, nil
}

func (s *service) BatchCheck(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]int64, error) {
	if len(mediaIDs) == 0 {
		return []int64{}, nil
	}

	items, err := s.repo.SelectByUserAndMediaIDs(ctx, userID, mediaType, mediaIDs)
	if err != nil {
		return nil, err
	}

	favoritedIDs := make([]int64, 0, len(items))
	for _, f := range items {
		favoritedIDs = append(favoritedIDs, f.MediaID)
	}
	return favoritedIDs, nil
}

// ============ enrich 调 media 服务 ============

// enrichWithMediaInfo 给收藏条目拼作品信息 (分组并发与失败降级在 mediaclient.BatchGetGrouped)。
func (s *service) enrichWithMediaInfo(ctx context.Context, items []*Favorite) ([]*FavoriteView, error) {
	refs := make([]client.MediaRef, len(items))
	for i, f := range items {
		refs[i] = client.MediaRef{MediaType: f.MediaType, MediaID: f.MediaID}
	}
	infos := client.BatchGetGrouped(ctx, s.mediaClient, refs, "favorite.list")
	views := make([]*FavoriteView, len(items))
	for i, f := range items {
		info, failed := infos.Find(f.MediaType, f.MediaID)
		views[i] = &FavoriteView{Favorite: f, MediaInfo: info, MediaInfoFailed: failed}
	}
	return views, nil
}

func (s *service) ListIDsOfType(ctx context.Context, userID binuuid.ID, mediaType string) ([]int64, error) {
	// 多取一个: 取满 max+1 个才说明超了
	ids, err := s.repo.ListMediaIDsByType(ctx, userID, mediaType, maxMarksOfType+1)
	if err != nil {
		return nil, err
	}
	if len(ids) > maxMarksOfType {
		return nil, ErrTooManyMarks
	}
	return ids, nil
}
