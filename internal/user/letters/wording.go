package letters

import (
	htmltemplate "html/template"
	"time"
)

// wording 一种信在一种语言里的文字。Lead 与 Foot 里的 {contact} 是联系管理员的邮箱写在哪。
type wording struct {
	Subject string
	// Heading 信头的大标题, 固定断成两行
	Heading [2]string
	Lead    string
	// LeadWithoutLink 信里没有链接时换成这句 (只有找回的信有)
	LeadWithoutLink string
	Button          string
	// WithoutButton 按钮打不开时怎么办, 后面接验证码
	WithoutButton string
	// More 按钮下面的次要链接
	More string
	// Alert 「不是你做的？」, 后面接找回的按钮, 或「请马上联系管理员」那一句
	Alert string
	Foot  string
}

// language 一种语言: 各种信共用的说法, 与每种信的文字。
type language struct {
	tag  string
	font htmltemplate.CSS

	codeLabel, setupCodeLabel, identifierLabel, newAddressLabel string

	// validFor 多久之内有效
	validFor func(time.Duration) string
	once     string
	// automatic 页脚: 这封信是自动发的; openSite 页脚里去网站的链接
	automatic, openSite string
	// contactNow 「请马上联系管理员」整句; contactOpen / contactClose 邮箱两边的括号
	contactNow, contactOpen, contactClose string
	// headingJoin 大标题两行连成一行时中间放什么; sentenceJoin 两句话之间放什么
	headingJoin, sentenceJoin string

	letters map[letterKind]wording
}

// languages 与内核支持的语言相同, 键是语言标签。
var languages = map[string]language{chinese.tag: chinese, japanese.tag: japanese, english.tag: english}
