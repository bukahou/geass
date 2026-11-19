package favorite

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"gorm.io/gorm"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// FavoriteView 是带 enrich (mediaInfo) 的对外视图。
type FavoriteView struct {
	*Favorite
	MediaInfo *client.MediaInfo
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
}

// 业务错误 (api 层映射到 connect.Code*)。
var (
	// ErrAlreadyFavorited Add 时该 media 已被收藏
	ErrAlreadyFavorited = errors.New("已收藏, 不可重复添加")
	// ErrNotFavorited Remove 时该 media 未被收藏
	ErrNotFavorited = errors.New("收藏不存在")
)

// Service 是 favorite 资源的业务层接口。
type Service interface {
	// List mediaTypes 为空 = 全部类型; 否则只查这几类 (数据库过滤, 分页准确)
	List(ctx context.Context, userID binuuid.ID, mediaTypes []string, page, pageSize int) (*Page, error)
	Add(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Remove(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Toggle(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	Check(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error)
	BatchCheck(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]int64, error)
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
	existing, err := s.repo.GetByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrAlreadyFavorited
	}

	f := &Favorite{
		UserID:    userID,
		MediaType: mediaType,
		MediaID:   mediaID,
	}
	if err := s.repo.Insert(ctx, f); err != nil {
		// 查完到写入之间被另一个请求抢先写进 (唯一键冲突) = 已经收藏, ⛔ 不是内部错误
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrAlreadyFavorited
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
		return nil, ErrNotFavorited
	}

	result := &StatusResult{
		Status:      "removed",
		IsFavorited: false,
	}
	return result, nil
}

func (s *service) Toggle(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*StatusResult, error) {
	existing, err := s.repo.GetByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}

	if existing != nil {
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
	existing, err := s.repo.GetByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, err
	}

	result := &StatusResult{
		IsFavorited: existing != nil,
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

// enrichWithMediaInfo 并发调 4 个 media subservice 拼 mediaInfo (跟 history 同模式)。
func (s *service) enrichWithMediaInfo(ctx context.Context, items []*Favorite) ([]*FavoriteView, error) {
	if len(items) == 0 {
		return []*FavoriteView{}, nil
	}

	// 按 mediaType 分组 ids (去重)
	groupedIDs := make(map[string]map[int64]struct{})
	for _, f := range items {
		if groupedIDs[f.MediaType] == nil {
			groupedIDs[f.MediaType] = make(map[int64]struct{})
		}
		groupedIDs[f.MediaType][f.MediaID] = struct{}{}
	}

	// 并发取 mediaInfo
	type result struct {
		mediaType string
		infos     map[int64]*client.MediaInfo
		err       error
	}

	resultCh := make(chan result, len(groupedIDs))
	var wg sync.WaitGroup

	for mt, idSet := range groupedIDs {
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}

		wg.Add(1)
		go func(mt string, ids []int64) {
			defer wg.Done()
			infos, err := s.mediaClient.BatchGetByType(ctx, mt, ids)
			resultCh <- result{mediaType: mt, infos: infos, err: err}
		}(mt, ids)
	}

	wg.Wait()
	close(resultCh)

	// 合并结果到 mediaType → id → MediaInfo
	mediaInfoMap := make(map[string]map[int64]*client.MediaInfo)
	for r := range resultCh {
		if r.err != nil {
			// 降级: 该类型不带作品信息, 列表照常返回 —— 但要留痕
			slog.WarnContext(ctx, "收藏列表拼作品信息失败, 该类型的条目不带作品信息",
				"media_type", r.mediaType, "err", r.err)
			continue
		}
		mediaInfoMap[r.mediaType] = r.infos
	}

	// 拼装 FavoriteView
	views := make([]*FavoriteView, len(items))
	for i, f := range items {
		var info *client.MediaInfo
		if typeMap := mediaInfoMap[f.MediaType]; typeMap != nil {
			info = typeMap[f.MediaID]
		}
		views[i] = &FavoriteView{
			Favorite:  f,
			MediaInfo: info,
		}
	}

	return views, nil
}
