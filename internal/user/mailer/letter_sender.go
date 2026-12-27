package mailer

import (
	"context"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/geass/internal/user/letters"
)

var _ localaccount.MessageSender = (*LetterSender)(nil)

// LetterSender 投递之前换上本站的文字与版式。
type LetterSender struct {
	next     localaccount.MessageSender
	composer *letters.Composer
}

// NewLetterSender 套在真正投递的 next 外面。
func NewLetterSender(next localaccount.MessageSender, composer *letters.Composer) *LetterSender {
	return &LetterSender{next: next, composer: composer}
}

// SendMessage 实现 localaccount.MessageSender。换不上时照样寄 (内核自带的文字): 收不到码比样子不好看严重得多。
func (s *LetterSender) SendMessage(ctx context.Context, m messages.Message) error {
	m = letters.Actual(ctx, m)
	composed, err := s.composer.Compose(m)
	if err != nil {
		slog.WarnContext(ctx, "信没换上本站的版式, 用内核自带的文字寄", "event", "mail.compose_failed", "kind", kindOf(m), "locale", m.Locale, "err", err)
		composed = m
	}
	return s.next.SendMessage(ctx, composed)
}
