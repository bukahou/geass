package favorite

import (
	"context"
	"errors"

	"gorm.io/gorm"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// ErrBadListPosition 翻页位置不是列表给出来的那种 (记录 id 不是正整数、没有或离谱的收藏时间)。
var ErrBadListPosition = errors.New("收藏列表的翻页位置无效")

// FavoriteView 是带 enrich (mediaInfo) 的对外视图。
type FavoriteView struct {
	*Favorite
	MediaInfo *client.MediaInfo
	// MediaInfoFailed MediaInfo 缺失是因为这次没取到 (⛔ 不是作品已经不在库里)。
	MediaInfoFailed bool
}

// PageRequest 取哪一页。After 给了就从它的下一条起取 PageSize 条, 不看 Page。
type PageRequest struct {
	Page, PageSize int
	After          *listposition.Row
}

// Page 是分页列表的统一返回结构。
type Page struct {
	Items    []*FavoriteView
	Total    int64
	Page     int
	PageSize int
	// Last 这一页最后一条的位置; 空页为 nil
	Last *listposition.Row
}

// StatusResult 是 Add/Remove/Check 的统一返回结构。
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
	List(ctx context.Context, userID binuuid.ID, mediaTypes []string, req PageRequest) (*Page, error)
	Add(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Remove(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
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

func (s *service) List(ctx context.Context, userID binuuid.ID, mediaTypes []string, req PageRequest) (*Page, error) {
	if req.After != nil && !req.After.Valid() {
		return nil, ErrBadListPosition
	}
	page, pageSize := req.Page, req.PageSize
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

	items, total, err := s.repo.ListByUserID(ctx, userID, mediaTypes, req.After, offset, pageSize)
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
	if n := len(items); n > 0 {
		result.Last = listposition.Of(items[n-1].CreatedAt, items[n-1].ID)
	}
	return result, nil
}

// ============ Add / Remove / Check ============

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
