package mailer

import (
	"context"
	"log/slog"
)

// NoopMailer 不真发邮件, 把邮件内容打印到 slog (含 token)。
//
// 开发期 / CI 用. 让本地开发者从日志里 copy token 测试邮件验证流程。
//
// 生产**严禁**用 NoopMailer (验证 token 会进日志)。
type NoopMailer struct {
	Logger *slog.Logger
}

// NewNoopMailer 构造。logger 为 nil 时使用 slog.Default()。
func NewNoopMailer(logger *slog.Logger) *NoopMailer {
	if logger == nil {
		logger = slog.Default()
	}
	return &NoopMailer{Logger: logger}
}

func (m *NoopMailer) Send(ctx context.Context, to, subject, htmlBody string) error {
	preview := htmlBody
	const maxPreview = 2000 // 够显示完整短邮件 (验证码/链接都在其中), dev 读日志取码用
	if len(preview) > maxPreview {
		preview = preview[:maxPreview] + "...(truncated)"
	}

	// 带 ctx: 开发期从这条日志能跳到触发它的完整调用链 (注册 / 找回密码等)
	m.Logger.InfoContext(ctx, "📧 邮件 (NoopMailer, 未真发送)",
		"to", to,
		"subject", subject,
		"body_preview", preview,
	)
	return nil
}
