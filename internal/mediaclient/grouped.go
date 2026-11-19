package mediaclient

import (
	"context"
	"log/slog"
	"sync"
)

// MediaRef 是一条要拼作品信息的引用。
type MediaRef struct {
	MediaType string
	MediaID   int64
}

// BatchGetGrouped 给一批引用拼作品信息: 按类型分组 (同类去重), 每类一次 BatchGetByType, 各类并发。
//
// 某一类取失败时该类缺省 (返回的 map 里没有这一类) 并记 WARN —— 列表照常返回、只是这一类不带作品信息,
// 不让一个下游把整页拖成错误。where 标明调用场景, 进日志。
// 返回 类型 → id → MediaInfo; 找不到的 id 在内层 map 里缺失。
func BatchGetGrouped(ctx context.Context, c MediaClient, refs []MediaRef, where string) map[string]map[int64]*MediaInfo {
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
		out = make(map[string]map[int64]*MediaInfo, len(grouped))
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
				return
			}
			mu.Lock()
			out[mt] = infos
			mu.Unlock()
		}(mt, ids)
	}
	wg.Wait()
	return out
}
