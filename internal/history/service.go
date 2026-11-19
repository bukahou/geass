package history

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// HistoryView 是带 enrich (mediaInfo) 的对外视图。
type HistoryView struct {
	*History
	MediaInfo *client.MediaInfo
}

// Page 是分页列表的统一返回结构。
type Page struct {
	Items    []*HistoryView
	Total    int64
	Page     int
	PageSize int
}

// ProgressResult 是 UpdateProgress 的计算结果。
type ProgressResult struct {
	ProgressPercent float64
	IsCompleted     bool
}

// ErrHistoryNotFound 没有这部作品 (或这一集) 的观看记录。
var ErrHistoryNotFound = errors.New("观看记录不存在")

// Service 是 history 资源的业务层接口。
type Service interface {
	// 查询
	// List 每部作品一条 (最近播放的那一集), 按 filter 在数据库里过滤, 分页准确
	List(ctx context.Context, userID binuuid.ID, filter ListFilter, page, pageSize int) (*Page, error)
	// GetProgress 取某作品最近播放的那一集; 没有记录返回 ErrHistoryNotFound
	GetProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*HistoryView, error)
	// GetAnimeEpisodeProgress 取 anime 某一集; 没有记录返回 ErrHistoryNotFound
	GetAnimeEpisodeProgress(ctx context.Context, userID binuuid.ID, animeID int64, episode int32) (*HistoryView, error)

	// 写入
	RecordPlay(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32) error
	UpdateProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32,
		watchDuration, totalDuration int32) (*ProgressResult, error)

	// 日记 (自动聚合, 原料是 watch_log)
	// types: 内容领域的类型集合 (空 = 不过滤)
	DiaryByMonth(ctx context.Context, userID binuuid.ID, month, tz string, types []string) ([]DiaryDayView, error)
	DiarySummary(ctx context.Context, userID binuuid.ID, month, tz string, types []string) (*DiarySummaryView, error)

	// 注: Delete / Clear 暂不开放, 后续视需求恢复
}

type service struct {
	repo        Repository
	mediaClient client.MediaClient
	// watchLog 是【附带产物】的存储 (日记的原料)。
	// ⚠️ 可为 nil —— 未接线时进度照常工作, 只是没有日记数据。
	watchLog WatchLogStore
}

// NewService 工厂构造。repo + mediaClient 由 register.go 注入。
func NewService(repo Repository, mediaClient client.MediaClient, watchLog WatchLogStore) Service {
	return &service{
		watchLog:    watchLog,
		repo:        repo,
		mediaClient: mediaClient,
	}
}

// ============ 查询 ============

func (s *service) List(ctx context.Context, userID binuuid.ID, filter ListFilter, page, pageSize int) (*Page, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	// 每部作品一条 (最近播放的那一集), 分页与 total 都按作品计
	items, total, err := s.repo.ListLatestPerMedia(ctx, userID, filter, offset, pageSize)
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

func (s *service) GetProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*HistoryView, error) {
	h, err := s.repo.GetLatestByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, asHistoryNotFound(err)
	}
	return s.enrichSingle(ctx, h)
}

func (s *service) GetAnimeEpisodeProgress(ctx context.Context, userID binuuid.ID, animeID int64, episode int32) (*HistoryView, error) {
	h, err := s.repo.GetByUserMediaEpisode(ctx, userID, MediaTypeAnime, animeID, normalizeEpisode(episode))
	if err != nil {
		return nil, asHistoryNotFound(err)
	}
	return s.enrichSingle(ctx, h)
}

// asHistoryNotFound 把存储层的「没查到」换成本服务的哨兵错误, 其它错误原样返回。
func asHistoryNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrHistoryNotFound
	}
	return err
}

// ============ 写入 ============

// normalizeEpisode 单集资源与未带集号的请求都记在第 1 集。
func normalizeEpisode(episode int32) int32 {
	if episode < 1 {
		return 1
	}
	return episode
}

// findEpisode 取这一集的行; found = false 表示还没有这一集的记录。
func (s *service) findEpisode(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32) (h *History, found bool, err error) {
	h, err = s.repo.GetByUserMediaEpisode(ctx, userID, mediaType, mediaID, episode)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return h, true, nil
}

func (s *service) RecordPlay(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32) error {
	episode = normalizeEpisode(episode)
	existing, found, err := s.findEpisode(ctx, userID, mediaType, mediaID, episode)
	if err != nil {
		return err
	}

	if found {
		// 这一集已有记录 → 只刷新播放时间, 不动进度
		err := s.repo.TouchPlayedAtByID(ctx, existing.ID)
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// 读到之后行又没了 → 按新的一集插入
	}

	return s.repo.Insert(ctx, &History{
		UserID:    userID,
		MediaType: mediaType,
		MediaID:   mediaID,
		Episode:   episode,
	})
}

func (s *service) UpdateProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64, episode int32,
	watchDuration, totalDuration int32) (*ProgressResult, error) {

	progressPercent := 0.0
	isCompleted := false
	if totalDuration > 0 {
		progressPercent = float64(watchDuration) / float64(totalDuration) * 100
		isCompleted = progressPercent >= IsCompletedThreshold
	}
	result := &ProgressResult{
		ProgressPercent: progressPercent,
		IsCompleted:     isCompleted,
	}

	episode = normalizeEpisode(episode)
	existing, found, err := s.findEpisode(ctx, userID, mediaType, mediaID, episode)
	if err != nil {
		return nil, err
	}

	// ⭐ 在【更新之前】算这一段看了多久 —— 更新之后 existing 的旧位置就没了。
	// 基准必须是【同一集】的上次位置: 拿别的集的位置相减, 换集后的观看时长会被算成负数丢掉。
	// ⚠️ 顺序不可调换。
	s.recordWatchDelta(ctx, userID, mediaType, mediaID, episode, existing, watchDuration, time.Now())

	if found {
		err := s.repo.UpdateProgressByID(ctx, existing.ID, watchDuration, totalDuration, progressPercent, isCompleted)
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		// 读到之后行又没了 → 按新的一集插入
	}

	h := &History{
		UserID:          userID,
		MediaType:       mediaType,
		MediaID:         mediaID,
		Episode:         episode,
		WatchDuration:   watchDuration,
		TotalDuration:   totalDuration,
		ProgressPercent: progressPercent,
		IsCompleted:     isCompleted,
	}
	if err := s.repo.Insert(ctx, h); err != nil {
		return nil, err
	}
	return result, nil
}

// ============ enrich 调 media 服务 ============

// enrichWithMediaInfo 并发调 4 个 media subservice 拼 mediaInfo。
//
// 设计:
//   - 按 mediaType 分组 ids, 减少 RPC 调用次数 (N → 最多 4)
//   - 各类型并发 goroutine, 总 RT = max(各类型 RT)
//   - 任一类型 RPC 失败时记日志, 该类型 items 的 mediaInfo 留 nil (降级不阻塞)
func (s *service) enrichWithMediaInfo(ctx context.Context, items []*History) ([]*HistoryView, error) {
	if len(items) == 0 {
		return []*HistoryView{}, nil
	}

	// 按 mediaType 分组 ids (去重)
	groupedIDs := make(map[string]map[int64]struct{})
	for _, h := range items {
		if groupedIDs[h.MediaType] == nil {
			groupedIDs[h.MediaType] = make(map[int64]struct{})
		}
		groupedIDs[h.MediaType][h.MediaID] = struct{}{}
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
			// 降级: 该 mediaType 的 enrich 失败, items.MediaInfo 留 nil —— 列表照常返回, 但要留痕
			slog.WarnContext(ctx, "历史列表拼作品信息失败, 该类型的条目不带作品信息",
				"media_type", r.mediaType, "err", r.err)
			continue
		}
		mediaInfoMap[r.mediaType] = r.infos
	}

	// 拼装 HistoryView
	views := make([]*HistoryView, len(items))
	for i, h := range items {
		var info *client.MediaInfo
		if typeMap := mediaInfoMap[h.MediaType]; typeMap != nil {
			info = typeMap[h.MediaID]
		}
		views[i] = &HistoryView{
			History:   h,
			MediaInfo: info,
		}
	}

	return views, nil
}

// enrichSingle 给单条 history 拼 mediaInfo (GetProgress 等场景用)。
func (s *service) enrichSingle(ctx context.Context, h *History) (*HistoryView, error) {
	infos, err := s.mediaClient.BatchGetByType(ctx, h.MediaType, []int64{h.MediaID})
	if err != nil {
		slog.WarnContext(ctx, "进度拼作品信息失败, 按不带作品信息返回",
			"media_type", h.MediaType, "media_id", h.MediaID, "err", err)
		// 降级: enrich 失败仍返回历史记录, 仅 mediaInfo 为 nil
		return &HistoryView{History: h, MediaInfo: nil}, nil
	}
	return &HistoryView{
		History:   h,
		MediaInfo: infos[h.MediaID],
	}, nil
}
