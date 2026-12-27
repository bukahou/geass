package mailer

import (
	"context"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// NoopMailer 不真发, 只记一条日志。给没配发信的环境用。
//
// ⛔ 日志里没有验证码, 连主题与正文都不记: 日志会送去别处, 看得到日志的人就能替别人完成找回。
// 开发时要收信就配一个测试收件箱 (GEASS_USER_MAILER=smtp)。
type NoopMailer struct{}

// NewNoopMailer 构造。
func NewNoopMailer() *NoopMailer { return &NoopMailer{} }

// SendMessage 实现 localaccount.MessageSender。
func (*NoopMailer) SendMessage(ctx context.Context, m messages.Message) error {
	slog.InfoContext(ctx, "有一封信, 这个环境不发信", "event", "mail.not_sent", "kind", kindOf(m), "locale", m.Locale)
	return nil
}
