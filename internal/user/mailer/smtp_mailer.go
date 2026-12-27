package mailer

import (
	"context"
	"crypto/tls"
	"fmt"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
	"github.com/wneessen/go-mail"
)

// SMTPConfig SMTP 服务器配置。
type SMTPConfig struct {
	Host     string // smtp.gmail.com / smtp.sendgrid.net / email-smtp.<region>.amazonaws.com
	Port     int    // 587 (STARTTLS)
	Username string // Gmail 邮箱 / SendGrid "apikey" / SES SMTP username
	Password string // Gmail 应用专用密码 / SendGrid API Key / SES SMTP password
	From     string // 发件人显示名 + 邮箱, e.g. "Geass <noreply@example.com>"
	// TLS 连服务器用的 TLS 设置; nil = 按 Host 校验证书 (线上都用它), 测试里换成认得测试证书的
	TLS *tls.Config
}

// SMTPMailer 用 SMTP 真发。每封信新建一条连接 (简单可靠, 不池化); 重试与排队不在这里做,
// 失败由内核发 verification.send_failed / email.notify_failed 事件。
type SMTPMailer struct {
	cfg SMTPConfig
}

// NewSMTPMailer 构造 (启动期不连 SMTP, 实际发信时才连)。
func NewSMTPMailer(cfg SMTPConfig) *SMTPMailer {
	return &SMTPMailer{cfg: cfg}
}

// SendMessage 实现 localaccount.MessageSender。
func (s *SMTPMailer) SendMessage(ctx context.Context, m messages.Message) error {
	msg := mail.NewMsg()
	if err := msg.From(s.cfg.From); err != nil {
		return fmt.Errorf("设置发件人失败: %w", err)
	}
	if err := msg.To(m.To); err != nil {
		return fmt.Errorf("设置收件人失败: %w", err)
	}
	msg.Subject(m.Subject)
	msg.SetGenHeader(mail.HeaderContentLang, m.Locale)
	msg.SetBodyString(mail.TypeTextPlain, m.Text)
	if m.HTML != "" { // 本站没写的种类用内核自带的文字, 只有纯文本
		msg.AddAlternativeString(mail.TypeTextHTML, m.HTML)
	}

	options := []mail.Option{
		mail.WithPort(s.cfg.Port),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(s.cfg.Username),
		mail.WithPassword(s.cfg.Password),
	}
	if s.cfg.TLS != nil {
		options = append(options, mail.WithTLSConfig(s.cfg.TLS))
	}
	client, err := mail.NewClient(s.cfg.Host, options...)
	if err != nil {
		return fmt.Errorf("初始化 SMTP 客户端失败: %w", err)
	}
	if err := client.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("发送邮件失败 (%s): %w", kindOf(m), err)
	}
	return nil
}
