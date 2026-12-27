package identitykernel

import (
	"context"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/audit"
)

// logEvent 把内核的事件写进日志。告警与统计认 event 字段, ⛔ 不认 msg。
//
// 事件里没有令牌、授权码与稳定键 (内核的约定); Detail 是给人看的补充说明, 这个入口用不到, 不记。
// 会被并发调用, 且在处理请求的途中同步调用 —— 只写日志, 不做别的。
func logEvent(ctx context.Context, e audit.Event) {
	attrs := []any{"event", string(e.Kind)}
	if e.Provider != "" {
		attrs = append(attrs, "provider", e.Provider)
	}
	if e.Reason != "" {
		attrs = append(attrs, "reason", e.Reason)
	}
	if e.UserID != "" {
		attrs = append(attrs, "user_id", string(e.UserID))
	}
	if e.Kind == audit.UpstreamSignedIn {
		attrs = append(attrs, "created", e.Created)
	}
	slog.Log(ctx, levelOf(e.Kind), messageOf(e.Kind), attrs...)
}

// levelOf 事件的日志级别。⛔ 不能只看 Kind.Degraded(): 它只说「某道防护此刻没有生效」。
func levelOf(kind audit.Kind) slog.Level {
	switch {
	case kind == audit.AccountDeletionFailed:
		return slog.LevelError
	case kind.Degraded():
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

func messageOf(kind audit.Kind) string {
	switch kind {
	case audit.UpstreamSignedIn:
		return "第三方登录成功"
	case audit.UpstreamFailed:
		return "第三方登录没有成功"
	case audit.BackgroundTaskPanicked:
		return "身份内核的后台任务 panic, 已重启"
	default:
		// 没专门写说法的也照样记, ⛔ 不漏
		return "身份内核事件"
	}
}
