package mediaclient

import (
	"context"
	"errors"
	"log/slog"
	"sync"
)

// MediaRef 是一条要拼作品信息的引用。
type MediaRef struct {
	MediaType string
	MediaID   int64
}

// GroupedInfos 一批引用的作品信息。
type GroupedInfos struct {
	byType map[string]map[int64]*MediaInfo
	failed map[string]bool // 这次没取到的类型
}

// Find 这条引用的作品信息。info 为 nil 时 failed 说明原因: true = 这次没取到; false = 作品已经不在库里。
func (g GroupedInfos) Find(mediaType string, mediaID int64) (info *MediaInfo, failed bool) {
	return g.byType[mediaType][mediaID], g.failed[mediaType]
}

// BatchGetGrouped 给一批引用拼作品信息: 按类型分组 (同类去重), 每类一次 BatchGetByType, 各类并发。
//
// 某一类取失败时只有这一类没有作品信息 (Find 的 failed 为 true) 并记 WARN —— 列表照常返回,
// 不让一个下游把整页拖成错误; 整页都没取到算不算失败由对外的那一层定。where 标明调用场景, 进日志。
func BatchGetGrouped(ctx context.Context, c MediaClient, refs []MediaRef, where string) GroupedInfos {
	grouped := make(map[string]map[int64]struct{})
	for _, r := range refs {
		if grouped[r.MediaType] == nil {
			grouped[r.MediaType] = make(map[int64]struct{})
		}
		grouped[r.MediaType][r.MediaID] = struct{}{}
	}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = GroupedInfos{byType: make(map[string]map[int64]*MediaInfo, len(grouped)), failed: map[string]bool{}}
	)
	for mt, idSet := range grouped {
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		wg.Add(1)
		go func(mt string, ids []int64) {
			defer wg.Done()
			infos, err := c.BatchGetByType(ctx, mt, ids)
			if err != nil {
				slog.WarnContext(ctx, "拼作品信息失败, 该类型的条目不带作品信息",
					"where", where, "media_type", mt, "count", len(ids), "err", err)
			}
			mu.Lock()
			defer mu.Unlock()
			out.byType[mt] = infos
			// 没有对应服务的类型 (存量记录) 不算「这次没取到」: 重试也不会有, 按作品已经不在库里处理
			out.failed[mt] = err != nil && !errors.Is(err, ErrUnsupportedMediaType)
		}(mt, ids)
	}
	wg.Wait()
	return out
}
