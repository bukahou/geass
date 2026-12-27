package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"time"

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
	// Timeout 连上去、以及之后没有动静时等多久; 0 = go-mail 的缺省 (15 秒)
	Timeout time.Duration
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

// SendMessage 实现 localaccount.MessageSender。没寄出时返回 *DeliveryError。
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
	if s.cfg.Timeout > 0 {
		options = append(options, mail.WithTimeout(s.cfg.Timeout))
	}
	client, err := mail.NewClient(s.cfg.Host, options...)
	if err != nil {
		return fmt.Errorf("初始化 SMTP 客户端失败: %w", err)
	}
	err = client.DialAndSendWithContext(ctx, msg)
	switch {
	case err == nil:
		return nil
	case msg.IsDelivered():
		// 服务器已经收下了, 只是告别时出了错: 说成没寄出的话, 人会再要一封, 后台也会记错
		slog.WarnContext(ctx, "信寄出去了, 断开与发信服务器的连接时出错", "event", "mail.close_failed", "kind", kindOf(m), "err", err)
		return nil
	default:
		return &DeliveryError{Reason: classify(ctx, err), Err: fmt.Errorf("发送邮件失败 (%s): %w", kindOf(m), err)}
	}
}
