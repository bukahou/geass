// Package mailer 提供邮件发送的 Facade + 多实现。
//
// 实现:
//   - SMTPMailer: 真发邮件 (Gmail / SendGrid / SES 等 SMTP 协议任意实现)
//   - NoopMailer: 开发期占位, console 打印邮件内容 (含 token)
//
// 配置切换 (cmd/user/main.go):
//
//	GEASS_USER_MAILER=noop  → NoopMailer (默认)
//	GEASS_USER_MAILER=smtp  → SMTPMailer (需配 SMTP env)
//
// 模板:
//   - templates/verify_email.html.tmpl (邮箱验证)
//   - templates/reset_password.html.tmpl (密码重置)
//   - 通过 go:embed 编译进二进制, 不依赖运行时文件系统
package mailer

import (
	"context"
	"embed"
)

// Mailer 是邮件发送 Facade。
//
// 实现要求:
//   - Send 同步发送 (调用方决定要不要异步包装)
//   - htmlBody 是已渲染好的 HTML (调用方负责模板渲染)
//   - 失败返 error, 调用方决定降级 / 重试
type Mailer interface {
	Send(ctx context.Context, to, subject, htmlBody string) error
}

// Templates 是内嵌的邮件模板文件系统 (go:embed).
//
//go:embed templates/*.tmpl
var Templates embed.FS
