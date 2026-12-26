package history

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"

	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/listposition"
)

// HistoryView 是带 enrich (mediaInfo) 的对外视图。
type HistoryView struct {
	*History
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
	Items    []*HistoryView
	Total    int64
	Page     int
	PageSize int
	// Last 这一页最后一条的位置; 空页为 nil
	Last *listposition.Row
}

// ProgressResult 是 UpdateProgress 的计算结果。
type ProgressResult struct {
	ProgressPercent float64
	IsCompleted     bool
	// ResumeSeconds 再放这一集时从第几秒开始 (规则见 History.ResumeSeconds)
	ResumeSeconds int32
}

// ErrHistoryNotFound 没有这部作品 (或这一集) 的观看记录。
var ErrHistoryNotFound = errors.New("观看记录不存在")

// ErrBadListPosition 翻页位置不是列表给出来的那种 (记录 id 不是正整数、没有或离谱的播放时间)。
var ErrBadListPosition = errors.New("观看历史的翻页位置无效")

// Service 是 history 资源的业务层接口。
type Service interface {
	// 查询
	// List 每部作品一条 (最近播放的那一集), 按 filter 在数据库里过滤, 分页准确
	List(ctx context.Context, userID binuuid.ID, filter ListFilter, req PageRequest) (*Page, error)
	// GetProgress 取某作品最近播放的那一集; 没有记录返回 ErrHistoryNotFound
	GetProgress(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*HistoryView, error)
	// GetProgressWithEpisodes 同 GetProgress, 另给出这部作品每一集的进度 (每集一条, 集号升序); 没有记录返回 ErrHistoryNotFound
	GetProgressWithEpisodes(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*HistoryView, []*History, error)
	// ListLatestByMedias 几部作品各自最近播放的那一行 (与 GetProgress 同一取法), 顺序同 mediaIDs (重复的只算一次);
	// 没有记录的作品不在结果里。不补媒体信息。
	ListLatestByMedias(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*History, error)
	// ListLatestOfType 这一类里有记录的全部作品各自最近播放的那一行 (同一取法), 最近播放在前; 不补媒体信息。
	// 超过 maxLatestOfType 部 → ErrTooManyProgress (⛔ 不截断)。
	ListLatestOfType(ctx context.Context, userID binuuid.ID, mediaType string) ([]*History, error)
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

func (s *service) List(ctx context.Context, userID binuuid.ID, filter ListFilter, req PageRequest) (*Page, error) {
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
	// 单页上限: library 取最近 200 部作品算已看集数, 其余调用方 (网关) 每页 ≤ 50; 更大的请求按上限取, 不报错
	if pageSize > 200 {
		pageSize = 200
	}
	offset := (page - 1) * pageSize

	// 每部作品一条 (最近播放的那一集), 分页与 total 都按作品计
	items, total, err := s.repo.ListLatestPerMedia(ctx, userID, filter, req.After, offset, pageSize)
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
		result.Last = listposition.Of(items[n-1].PlayedAt, items[n-1].ID)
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

func (s *service) GetProgressWithEpisodes(ctx context.Context, userID binuuid.ID, mediaType string, mediaID int64) (*HistoryView, []*History, error) {
	// 作品级进度与各集进度取自同一次查询: 分两次查的话, 中间插进一次上报会让两者对不上
	rows, err := s.repo.ListByUserAndMedia(ctx, userID, mediaType, mediaID)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, ErrHistoryNotFound
	}
	view, err := s.enrichSingle(ctx, rows[0])
	if err != nil {
		return nil, nil, err
	}
	return view, latestPerEpisode(rows), nil
}

func (s *service) ListLatestByMedias(ctx context.Context, userID binuuid.ID, mediaType string, mediaIDs []int64) ([]*History, error) {
	rows, err := s.repo.ListByUserAndMedias(ctx, userID, mediaType, mediaIDs)
	if err != nil {
		return nil, err
	}
	// rows 已按 latestFirst 排序: 每部作品第一次出现的那行就是它最近播放的那一行
	latest := make(map[int64]*History, len(mediaIDs))
	for _, h := range rows {
		if _, ok := latest[h.MediaID]; !ok {
			latest[h.MediaID] = h
		}
	}
	out := make([]*History, 0, len(latest))
	for _, id := range mediaIDs {
		if h, ok := latest[id]; ok {
			out = append(out, h)
			delete(latest, id) // 请求里重复的 id 只出一次
		}
	}
	return out, nil
}

// maxLatestOfType ListLatestOfType 一次最多给几部: 一类作品的全部记录一次读进内存, 要有上限 (音声全库不到一千集)。
const maxLatestOfType = 5000

// ErrTooManyProgress 这一类的记录超过 maxLatestOfType 部。
var ErrTooManyProgress = fmt.Errorf("这一类的观看记录超过 %d 部, 不能一次全部给出", maxLatestOfType)

func (s *service) ListLatestOfType(ctx context.Context, userID binuuid.ID, mediaType string) ([]*History, error) {
	// 多取一行: 取满 max+1 行才说明超了 (与「恰好 max 部」分得开), ⛔ 不靠 total 再查一次
	rows, _, err := s.repo.ListLatestPerMedia(ctx, userID, ListFilter{MediaTypes: []string{mediaType}}, nil, 0, maxLatestOfType+1)
	if err != nil {
		return nil, err
	}
	if len(rows) > maxLatestOfType {
		return nil, ErrTooManyProgress
	}
	return rows, nil
}

// latestPerEpisode 每集留一行 (rows 已按 latestFirst 排序, 同一集的重复行取最近播放的那行,
// 与 GetByUserMediaEpisode 的取法一致), 按集号升序返回。
func latestPerEpisode(rows []*History) []*History {
	seen := make(map[int32]bool, len(rows))
	out := make([]*History, 0, len(rows))
	for _, h := range rows {
		if seen[h.Episode] {
			continue
		}
		seen[h.Episode] = true
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Episode < out[j].Episode })
	return out
}

func (s *service) GetAnimeEpisodeProgress(ctx context.Context, userID binuuid.ID, animeID int64, episode int32) (*HistoryView, error) {
	h, err := s.repo.GetByUserMediaEpisode(ctx, userID, mediatype.Anime, animeID, normalizeEpisode(episode))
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

	return s.repo.InsertPlay(ctx, &History{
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
		progressPercent = min(float64(watchDuration)/float64(totalDuration)*100, maxProgressPercent)
		isCompleted = progressPercent >= IsCompletedThreshold
	}
	result := &ProgressResult{
		ProgressPercent: progressPercent,
		IsCompleted:     isCompleted,
		ResumeSeconds:   (&History{WatchDuration: watchDuration, IsCompleted: isCompleted}).ResumeSeconds(),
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
	if err := s.repo.InsertProgress(ctx, h); err != nil {
		return nil, err
	}
	return result, nil
}

// ============ enrich 调 media 服务 ============

// enrichWithMediaInfo 给历史条目拼作品信息 (分组并发与失败降级在 mediaclient.BatchGetGrouped)。
func (s *service) enrichWithMediaInfo(ctx context.Context, items []*History) ([]*HistoryView, error) {
	refs := make([]client.MediaRef, len(items))
	for i, h := range items {
		refs[i] = client.MediaRef{MediaType: h.MediaType, MediaID: h.MediaID}
	}
	infos := client.BatchGetGrouped(ctx, s.mediaClient, refs, "history.list")
	views := make([]*HistoryView, len(items))
	for i, h := range items {
		info, failed := infos.Find(h.MediaType, h.MediaID)
		views[i] = &HistoryView{History: h, MediaInfo: info, MediaInfoFailed: failed}
	}
	return views, nil
}

// enrichSingle 给单条 history 拼 mediaInfo (GetProgress 等场景用); 取不到时仍返回进度, 只是没有 mediaInfo。
func (s *service) enrichSingle(ctx context.Context, h *History) (*HistoryView, error) {
	ref := client.MediaRef{MediaType: h.MediaType, MediaID: h.MediaID}
	info, failed := client.BatchGetGrouped(ctx, s.mediaClient, []client.MediaRef{ref}, "history.progress").Find(ref.MediaType, ref.MediaID)
	return &HistoryView{History: h, MediaInfo: info, MediaInfoFailed: failed}, nil
}
