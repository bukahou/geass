package shared

import (
	"context"
	"log/slog"
	"sync"

	"connectrpc.com/connect"
)

// LogDegraded 记下「这一块取不到、按缺失处理」: 聚合端点里单个下游失败时整块省略而不报错 (失败不阻塞),
// 但必须留痕 —— 否则「查不到」与「没有」在日志里也分不出来。NotFound 是「没有」的正常结果, 不记。
func LogDegraded(ctx context.Context, where string, err error, attrs ...any) {
	code := connect.CodeOf(err)
	if code == connect.CodeNotFound {
		return
	}
	slog.WarnContext(ctx, "网关降级: 这一块按缺失处理",
		append([]any{"where", where, "code", code.String(), "err", err}, attrs...)...)
}

// Failures 收集一次聚合里取失败的块 (可并发调用; 零值可用)。
//
// 聚合端点的规则: 有内容时缺的那块省略, 照常返回; 但【一块内容都没有】时, 空的结果必须是真的空 ——
// 有块是取失败的就返回那次失败, ⛔ 不把「没查到东西」与「没查成」答成同一个空列表。
type Failures struct {
	mu    sync.Mutex
	first error
}

// Add 记一块取失败 (同 LogDegraded, 顺带留住第一个错误)。NotFound 是「没有」, 不算失败。
func (f *Failures) Add(ctx context.Context, where string, err error, attrs ...any) {
	LogDegraded(ctx, where, err, attrs...)
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.first == nil {
		f.first = err
	}
}

// ErrIfEmpty items = 这次拿到的内容数。一个都没有、且有块取失败时返回那次失败; 其余情况 nil。
func (f *Failures) ErrIfEmpty(items int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if items > 0 {
		return nil
	}
	return f.first
}
