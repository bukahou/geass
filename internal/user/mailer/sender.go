package mailer

import (
	"context"
	"fmt"

	"github.com/bukahou/geass-v3/pkg/localauth"
)

// VerificationSender 把模块的 MessageSender 契约适配到本应用的 Mailer + 模板。
//
// ⭐ 模板与主题在这里, 模块只给 (用途, 码, 通知种类)。将来加短信通道也是在这一层换实现。
type VerificationSender struct {
	m Mailer
}

// NewVerificationSender 构造适配器。
func NewVerificationSender(m Mailer) *VerificationSender { return &VerificationSender{m: m} }

var _ localauth.MessageSender = (*VerificationSender)(nil)

func (s *VerificationSender) SendVerification(ctx context.Context, msg localauth.VerificationMessage) error {
	var subject, body string
	var err error
	data := TemplateData{Code: msg.Code, NewAddress: msg.NewAddress}

	switch {
	case msg.Notice == localauth.NoticeExistingAccount:
		subject, body, err = RenderExistingAccountNotice(data)
	case msg.Notice == localauth.NoticeEmailChanged:
		subject, body, err = RenderEmailChangedNotice(data)
	case msg.Purpose == localauth.PurposeRegister:
		subject, body, err = RenderRegisterCode(data)
	case msg.Purpose == localauth.PurposeRecoverPassword:
		subject, body, err = RenderResetCode(data)
	case msg.Purpose == localauth.PurposeChangeEmail:
		subject, body, err = RenderEmailChangeCode(data)
	default:
		// ⛔ 不静默丢: 一个没模板的用途等于"码永远发不出去", 而调用方是异步的, 看不到。
		return fmt.Errorf("没有对应模板的验证消息: purpose=%s notice=%s", msg.Purpose, msg.Notice)
	}
	if err != nil {
		return err
	}
	return s.m.Send(ctx, msg.To, subject, body)
}
