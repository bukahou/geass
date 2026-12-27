package letters

import (
	htmltemplate "html/template"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// 网页上的地址, 接在 Options.SiteURL 后面。
const (
	pathSetup    = "/setup"
	pathLogin    = "/login"
	pathRecovery = "/recovery"
)

// page 两份版式用的数据。
type page struct {
	Lang    string
	Font    htmltemplate.CSS
	Subject string
	// Preview 收件箱列表与锁屏通知里, 标题后面那一小段
	Preview string
	// Heading 大标题, 一项一行; HeadingLine 纯文本里连成一行
	Heading     []string
	HeadingLine string
	HeaderImage string
	Blocks      []block
	Foot        *sentence
	Automatic   string
	SiteURL     string
	SiteLabel   string
}

// block 正文里的一块。Kind 决定怎么画, 用到哪几个字段看版式。
type block struct {
	Kind   string
	Font   htmltemplate.CSS
	Text   string
	Label  string
	Value  string
	Groups []string
	Valid  string
	URL    string
	Who    *sentence
}

// sentence 一句话, 中间可能要写联系谁的邮箱 (没配时 Contact 为空)。
type sentence struct {
	Before, Open, Contact, Close, After string
}

func (c *Composer) page(l language, w wording, parts []part, m messages.Message) page {
	p := page{
		Lang: l.tag, Font: l.font, Subject: w.Subject, Heading: w.Heading[:], HeadingLine: strings.Join(w.Heading[:], l.headingJoin),
		HeaderImage: c.options.HeaderImage, Automatic: l.automatic, SiteURL: c.options.SiteURL, SiteLabel: l.openSite,
	}
	lead := w.Lead
	if w.LeadWithoutLink != "" && m.Link == "" {
		lead = w.LeadWithoutLink
	}
	p.Preview = lead
	once := func(d time.Duration) string { return l.validFor(d) + " · " + l.once }
	for _, kind := range parts {
		switch kind {
		case partLead:
			p.add(block{Kind: "text", Text: lead})
		case partCode:
			p.Preview = l.codeLabel + " " + m.Code + " · " + l.validFor(m.ValidFor)
			p.add(block{Kind: "code", Value: m.Code, Valid: once(m.ValidFor)})
		case partSetupCode:
			p.Preview = l.identifierLabel + " " + m.Identifier + " · " + l.validFor(m.ValidFor)
			p.add(block{Kind: "setup_code", Label: l.setupCodeLabel, Groups: groupsOfFive(m.Code), Valid: once(m.ValidFor)})
		case partIdentifier:
			p.add(block{Kind: "row", Label: l.identifierLabel, Value: m.Identifier})
		case partNewAddress:
			p.add(block{Kind: "row", Label: l.newAddressLabel, Value: m.NewAddress})
		case partLink:
			if m.Link != "" {
				p.add(block{Kind: "button", Label: w.Button, URL: m.Link, Valid: once(m.LinkValidFor)}, block{Kind: "hint", Text: w.WithoutButton})
			}
		case partSetup:
			p.addButton(w.Button, pathSetup)
		case partLogin:
			p.addButton(w.Button, pathLogin)
			if p.SiteURL != "" {
				p.add(block{Kind: "more", Label: w.More, URL: p.SiteURL + pathRecovery})
			}
		case partRecovery:
			if p.SiteURL != "" {
				p.add(block{Kind: "alert", Text: w.Alert, Label: w.Button, URL: p.SiteURL + pathRecovery})
			} else { // 没有找回页可去, 只能找管理员
				p.Foot = c.sentence(l, w.Alert+l.sentenceJoin+l.contactNow)
			}
		}
	}
	if w.Foot != "" {
		p.Foot = c.sentence(l, w.Foot)
	}
	return p
}

func (p *page) add(blocks ...block) {
	for _, b := range blocks {
		b.Font = p.Font
		p.Blocks = append(p.Blocks, b)
	}
}

// addButton 去网站某一页的按钮; 没配网站地址时没有。
func (p *page) addButton(label, path string) {
	if p.SiteURL != "" {
		p.add(block{Kind: "button", Label: label, URL: p.SiteURL + path})
	}
}

// contactMark 文字里「联系谁的邮箱写在这里」的记号。
const contactMark = "{contact}"

func (c *Composer) sentence(l language, text string) *sentence {
	before, after, marked := strings.Cut(text, contactMark)
	s := &sentence{Before: before, After: after}
	if marked && c.options.Contact != "" {
		s.Open, s.Contact, s.Close = l.contactOpen, c.options.Contact, l.contactClose
	}
	return s
}

// groupsOfFive 设定码五个字一组, 好照着敲; 剩下不够五个的并进最后一组。
func groupsOfFive(code string) []string {
	const size = 5
	var groups []string
	for len(code) >= 2*size {
		groups, code = append(groups, code[:size]), code[size:]
	}
	return append(groups, code)
}

// wholeHours 正好是整小时时给出小时数, 不然按分钟说。
func wholeHours(d time.Duration) (hours int, whole bool) {
	return int(d / time.Hour), d >= time.Hour && d%time.Hour == 0
}
