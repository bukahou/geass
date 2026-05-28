package mailer

import (
	"context"
	"fmt"

	"github.com/wneessen/go-mail"
)

// SMTPConfig SMTP 服务器配置。
type SMTPConfig struct {
	Host     string // smtp.gmail.com / smtp.sendgrid.net / email-smtp.<region>.amazonaws.com
	Port     int    // 587 (STARTTLS) / 465 (TLS) / 25 (plain, 仅本地)
	Username string // Gmail 邮箱 / SendGrid "apikey" / SES SMTP username
	Password string // Gmail 应用专用密码 / SendGrid API Key / SES SMTP password
	From     string // 发件人显示名 + 邮箱, e.g. "Geass <noreply@bukahou.com>"
}

// SMTPMailer 用 SMTP 真发邮件。
//
// 库: github.com/wneessen/go-mail (现代化 Go SMTP 库, 维护活跃, 支持 TLS/STARTTLS)
//
// 性能注意:
//   - 每次 Send 都新建 SMTP 连接 (简单可靠, v1 不池化)
//   - 高并发场景考虑连接池 / 异步队列
type SMTPMailer struct {
	cfg SMTPConfig
}

// NewSMTPMailer 构造 (启动期不连 SMTP, 实际 Send 时才连)。
func NewSMTPMailer(cfg SMTPConfig) *SMTPMailer {
	return &SMTPMailer{cfg: cfg}
}

func (m *SMTPMailer) Send(ctx context.Context, to, subject, htmlBody string) error {
	msg := mail.NewMsg()
	if err := msg.From(m.cfg.From); err != nil {
		return fmt.Errorf("设置发件人失败: %w", err)
	}
	if err := msg.To(to); err != nil {
		return fmt.Errorf("设置收件人失败: %w", err)
	}
	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextHTML, htmlBody)

	client, err := mail.NewClient(
		m.cfg.Host,
		mail.WithPort(m.cfg.Port),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(m.cfg.Username),
		mail.WithPassword(m.cfg.Password),
	)
	if err != nil {
		return fmt.Errorf("初始化 SMTP 客户端失败: %w", err)
	}

	if err := client.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("发送邮件失败: %w", err)
	}
	return nil
}
