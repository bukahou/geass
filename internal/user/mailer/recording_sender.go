package mailer

import (
	"context"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/geass/internal/user/model"
)

var _ localaccount.MessageSender = (*RecordingSender)(nil)

// DeliveryLog 寄信的记录存在哪 (repository.MailDeliveryRepository)。
type DeliveryLog interface {
	Insert(ctx context.Context, d *model.MailDelivery) error
}

// RecordingSender 套在真正投递的外面: 每寄一封记一行成没成。记不进去只留一条日志, 不影响发信。
//
// 走到投递这一步的才记得到: 码没签成、同时在寄的太多而没轮到的, 只有内核的 verification.send_failed / email.notify_failed 事件。
type RecordingSender struct {
	next localaccount.MessageSender
	log  DeliveryLog
}

// NewRecordingSender 套在 next 外面。
func NewRecordingSender(next localaccount.MessageSender, log DeliveryLog) *RecordingSender {
	return &RecordingSender{next: next, log: log}
}

// recordTimeout 记一行最多等多久。
const recordTimeout = 3 * time.Second

// SendMessage 实现 localaccount.MessageSender。
func (s *RecordingSender) SendMessage(ctx context.Context, m messages.Message) error {
	err := s.next.SendMessage(ctx, m)
	row := &model.MailDelivery{SentAt: time.Now().Truncate(time.Second), Kind: kindOf(m), Locale: m.Locale} // 列只存到秒, 交给数据库会四舍五入到将来
	if err != nil {
		row.Failure = new(string(reasonOf(err)))
	}
	// ⭐ 脱离投递的 ctx: 投递超时的话它已经到期了, 而那一次正是要记的
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if logErr := s.log.Insert(recordCtx, row); logErr != nil {
		slog.WarnContext(ctx, "这封信成没成没记下来, 后台的数会少一封", "event", "mail.record_failed", "kind", row.Kind, "err", logErr)
	}
	return err
}
