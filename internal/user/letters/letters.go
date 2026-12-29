// Package letters 本站寄出的信: 每一种信的文字 (中 / 日 / 英) 与版式。
//
// 什么时候寄、寄给谁、码与链接是什么都由身份内核定; 这里拿它给的结构化字段重写标题、纯文本与 HTML。
// 版式只有一份 (layout.html / layout.txt), 三种语言只换文字 (wording_*.go)。
package letters

import (
	"bytes"
	_ "embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var (
	//go:embed layout.html
	htmlSource string
	//go:embed layout.txt
	textSource string

	htmlLayout = htmltemplate.Must(htmltemplate.New("layout.html").Option("missingkey=error").Parse(htmlSource))
	textLayout = texttemplate.Must(texttemplate.New("layout.txt").Option("missingkey=error").Parse(textSource))
)

// Options 信里与部署有关的东西, 都可以不给。
type Options struct {
	// SiteURL 网站的地址 (不带末尾的 /), 按钮都指向它; 空 = 信里不出按钮与链接, 只有码与文字
	SiteURL string
	// Contact 「请联系管理员」后面写的邮箱; 空 = 不写具体地址
	Contact string
	// HeaderImage 信头背景图的完整 https 地址; 空 = 纯深色
	HeaderImage string
}

// Composer 按本站的文字与版式写信。
type Composer struct{ options Options }

// NewComposer 构造。
func NewComposer(o Options) *Composer { return &Composer{options: o} }

// Compose 换上本站的标题、纯文本与 HTML, 其余字段不动。本站没写的种类与语言原样返回 (内核自带的文字)。
func (c *Composer) Compose(m messages.Message) (messages.Message, error) {
	l, ok := languages[m.Locale]
	if !ok {
		return m, nil
	}
	kind := kindOf(m)
	parts, ok := layouts[kind]
	if !ok {
		return m, nil
	}
	w := l.letters[kind]
	page := c.page(l, w, parts, m)
	var htmlBody, textBody bytes.Buffer
	if err := htmlLayout.Execute(&htmlBody, page); err != nil {
		return m, fmt.Errorf("套信的 HTML 版式失败: %w", err)
	}
	if err := textLayout.Execute(&textBody, page); err != nil {
		return m, fmt.Errorf("套信的纯文本版式失败: %w", err)
	}
	m.Subject, m.HTML, m.Text = w.Subject, htmlBody.String(), strings.TrimSpace(textBody.String())+"\n"
	return m, nil
}

// letterKind 一种信: 发码的看用途, 通知看种类 (通知里的用途只是触发它的流程)。
type letterKind struct {
	purpose messages.Purpose
	notice  messages.Notice
}

func code(p messages.Purpose) letterKind  { return letterKind{purpose: p} }
func notice(n messages.Notice) letterKind { return letterKind{notice: n} }

func kindOf(m messages.Message) letterKind {
	if m.Notice != "" {
		return notice(m.Notice)
	}
	return code(m.Purpose)
}

// part 正文里的一块; 值也是模板里分支用的名字。
type part string

const (
	partLead       part = "lead"        // 开头那段话
	partCode       part = "code"        // 6 位验证码
	partSetupCode  part = "setup_code"  // 设定码, 几个字一组
	partIdentifier part = "identifier"  // 登录名
	partNewAddress part = "new_address" // 新邮箱
	partLink       part = "link"        // 内核给的链接 (按钮 + 有效期 + 打不开时怎么办)
	partSetup      part = "setup"       // 按钮: 设定页
	partLogin      part = "login"       // 按钮: 登录页, 与「忘了密码」
	partRecovery   part = "recovery"    // 「不是你做的？」+ 按钮: 找回页
)

// layouts 本站写的每一种信从上到下有哪几块。每种语言都要有同样的几种 (见 wording_*.go)。
var layouts = map[letterKind][]part{
	code(messages.PurposeRegister):        {partLead, partCode},
	code(messages.PurposeRecoverPassword): {partLead, partLink, partCode},
	code(messages.PurposeChangeEmail):     {partLead, partCode},
	code(messages.PurposeSetupPassword):   {partLead, partIdentifier, partSetupCode, partSetup},
	code(PurposePasswordChange):           {partLead, partCode},

	notice(messages.NoticeExistingAccount):   {partLead, partLogin},
	notice(messages.NoticeEmailChanged):      {partNewAddress, partLead},
	notice(messages.NoticePasswordChanged):   {partLead, partRecovery},
	notice(messages.NoticePasswordSet):       {partLead, partRecovery},
	notice(messages.NoticeRecoveryCompleted): {partLead, partRecovery},
	notice(messages.NoticeSetupIssued):       {partLead},
}
