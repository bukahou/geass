package shared

import (
	"context"
	"log/slog"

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
