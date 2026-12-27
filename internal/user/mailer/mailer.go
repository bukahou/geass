// Package mailer 把身份内核交出来的信投递出去。
//
// 什么时候寄、寄给谁、码是什么都在内核; 写成什么样在 letters 包。这里只管送:
//   - SMTPMailer: 真发 (任意 SMTP 服务)
//   - NoopMailer: 不发, 只留一条日志说「有这么一封信」
//   - LetterSender: 套在上面两个外面, 投递之前换上本站的文字与版式
//
// 前两个由 GEASS_USER_MAILER 选 (见 cmd/user/main.go)。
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
