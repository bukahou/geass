// Package mailer 把身份内核渲染好的信投递出去。
//
// 写什么 (用途、验证码、三种语言的正文) 都在内核, 这里只管送:
//   - SMTPMailer: 真发 (任意 SMTP 服务)
//   - NoopMailer: 不发, 只留一条日志说「有这么一封信」
//
// 由 GEASS_USER_MAILER 选 (见 cmd/user/main.go)。
//
// ⛔ 任何实现都不能把正文、主题、验证码与链接写进日志或错误里。
package mailer

import (
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var (
	_ localaccount.MessageSender = (*SMTPMailer)(nil)
	_ localaccount.MessageSender = (*NoopMailer)(nil)
)

// kindOf 这是哪一种信, 给日志用: 通知的种类, 或验证码的用途。
func kindOf(m messages.Message) string {
	if m.Notice != "" {
		return "notice:" + string(m.Notice)
	}
	return "code:" + string(m.Purpose)
}
