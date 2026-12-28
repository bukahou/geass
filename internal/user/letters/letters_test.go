package letters

import (
	"context"
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/i18n"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

const (
	site       = "https://site.example.test"
	setupCode  = "ABCDEFGHJKMNPQRSTVWXYZ2345"
	linkSecret = "sample-token-0123456789abcdefghij"
)

// ours 本站自己写了文字的信; kernelWords 内核会发而本站用不到的, 用内核自带的文字。
// 内核加了新的种类时, 两边都没有它, 下面的穷举就失败。
var (
	ourPurposes = []messages.Purpose{
		messages.PurposeRegister, messages.PurposeRecoverPassword, messages.PurposeChangeEmail, messages.PurposeSetupPassword, PurposePasswordChange,
	}
	ourNotices = []messages.Notice{
		messages.NoticeExistingAccount, messages.NoticeEmailChanged, messages.NoticePasswordChanged,
		messages.NoticePasswordSet, messages.NoticeRecoveryCompleted, messages.NoticeSetupIssued,
	}
	kernelPurposes = []messages.Purpose{messages.PurposeConfirmIdentity, messages.PurposeConfirmEmailChange, messages.PurposeSignIn}
	kernelNotices  = []messages.Notice{
		messages.NoticeAccountDeleted, messages.NoticeSecondFactorEnabled, messages.NoticeSecondFactorDisabled, messages.NoticeSecondFactorReset,
		messages.NoticeRecoveryCodesRegenerated, messages.NoticePasskeyAdded, messages.NoticePasskeyRemoved,
	}
)

func kernelCatalog(t *testing.T) *messages.Catalog {
	t.Helper()
	catalog, err := messages.DefaultCatalog(messages.CatalogOptions{Operator: i18n.Operator{Name: "Geass"}, DefaultLocale: "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

// rendered 内核渲染好、交给发信那一层的样子: 每一种都带上内核真的会给的字段。
func rendered(t *testing.T, m messages.Message, locale string) messages.Message {
	t.Helper()
	if m.Purpose == PurposePasswordChange { // 内核发的是找回的那封
		return Actual(ForPasswordChange(context.Background()), rendered(t, messages.Message{Purpose: messages.PurposeRecoverPassword}, locale))
	}
	m.Locale, m.To, m.Channel = locale, "someone@example.test", messages.ChannelEmail
	switch {
	case m.Notice == messages.NoticeEmailChanged:
		m.NewAddress = "new@example.test"
	case m.Notice != "":
	case m.Purpose == messages.PurposeSetupPassword:
		m.Code, m.ValidFor, m.Identifier = setupCode, 24*time.Hour, "mika"
	default:
		m.Code, m.ValidFor = "482913", 10*time.Minute
	}
	if m.Purpose == messages.PurposeRecoverPassword {
		m.Link, m.LinkValidFor = site+"/recovery#token="+linkSecret, 24*time.Hour
	}
	out, err := kernelCatalog(t).Render(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func compose(t *testing.T, o Options, m messages.Message) messages.Message {
	t.Helper()
	out, err := NewComposer(o).Compose(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func everyKind() (out []messages.Message) {
	for _, p := range append(messages.AllPurposes(), PurposePasswordChange) {
		out = append(out, messages.Message{Purpose: p})
	}
	for _, n := range messages.AllNotices() {
		out = append(out, messages.Message{Notice: n})
	}
	return out
}

func isOurs(m messages.Message) bool {
	if m.Notice != "" {
		return slices.Contains(ourNotices, m.Notice)
	}
	return slices.Contains(ourPurposes, m.Purpose)
}

func nameOf(m messages.Message) string { return string(m.Purpose) + string(m.Notice) }

var (
	styleBlock = regexp.MustCompile(`(?s)<(style|title)>.*?</(style|title)>`)
	tags       = regexp.MustCompile(`<[^>]*>`)
)

// visible HTML 里人看得到的文字 (连预览文字)。
func visible(body string) string {
	return html.UnescapeString(tags.ReplaceAllString(styleBlock.ReplaceAllString(body, " "), " "))
}

// 内核的每一种信 × 每一种语言: 要么是本站的文字与版式, 要么原样用内核的; 哪一种都有标题与正文, 没有漏填的格子。
func TestCompose_每一种信每一种语言(t *testing.T) {
	subjects := map[string]string{}
	for _, locale := range kernelCatalog(t).Locales() {
		for _, kind := range everyKind() {
			name := locale + " " + nameOf(kind)
			if !isOurs(kind) && !slices.Contains(kernelPurposes, kind.Purpose) && !slices.Contains(kernelNotices, kind.Notice) {
				t.Errorf("%s: 内核多了一种信, 要决定用谁的文字", name)
				continue
			}
			before := rendered(t, kind, locale)
			after := compose(t, Options{SiteURL: site}, before)
			if !isOurs(kind) {
				if after != before {
					t.Errorf("%s: 本站没写的种类应原样用内核的", name)
				}
				continue
			}
			if after.Subject == "" || after.Subject == before.Subject || after.Text == before.Text || after.HTML == "" {
				t.Errorf("%s: 没有换成本站的文字: 标题 %q, HTML %d 字节", name, after.Subject, len(after.HTML))
				continue
			}
			if other, dup := subjects[locale+after.Subject]; dup {
				t.Errorf("%s: 标题与 %s 相同", name, other)
			}
			subjects[locale+after.Subject] = name
			for _, body := range []string{after.Subject, after.Text, after.HTML} {
				for _, hole := range []string{"{{", "{contact}", "<no value>", "ZgotmplZ", "%!", `href=""`, "undefined"} {
					if strings.Contains(body, hole) {
						t.Errorf("%s: 有没填的格子 %q", name, hole)
					}
				}
			}
			if !strings.Contains(after.HTML, `<html lang="`+locale+`"`) {
				t.Errorf("%s: 没有写明语言", name)
			}
			// 收件人、流程、码这些是投递用的, 不能动
			after.Subject, after.Text, after.HTML = before.Subject, before.Text, before.HTML
			if after != before {
				t.Errorf("%s: 改动了标题与正文以外的字段", name)
			}
		}
	}
}

// 两份正文里都有该有的: 码、链接、登录名、新地址、有效期; 码与链接不进标题。
func TestCompose_该带的都带上(t *testing.T) {
	for _, tc := range []struct {
		kind messages.Message
		want []string
		link string
	}{
		{messages.Message{Purpose: messages.PurposeRegister}, []string{"482913", "10 分钟内有效"}, ""},
		{messages.Message{Purpose: messages.PurposeRecoverPassword}, []string{"482913", "10 分钟内有效", "24 小时内有效"}, site + "/recovery#token=" + linkSecret},
		{messages.Message{Purpose: messages.PurposeChangeEmail}, []string{"482913", "10 分钟内有效"}, ""},
		{messages.Message{Purpose: PurposePasswordChange}, []string{"482913", "10 分钟内有效", "说明有人登录着你的账号"}, ""},
		{messages.Message{Purpose: messages.PurposeSetupPassword}, []string{"mika", "24 小时内有效"}, site + "/setup"},
		{messages.Message{Notice: messages.NoticeExistingAccount}, []string{"忘了密码"}, site + "/login"},
		{messages.Message{Notice: messages.NoticeEmailChanged}, []string{"new@example.test"}, ""},
		{messages.Message{Notice: messages.NoticePasswordChanged}, []string{"不是你改的？"}, site + "/recovery"},
		{messages.Message{Notice: messages.NoticePasswordSet}, []string{"不是你设的？"}, site + "/recovery"},
		{messages.Message{Notice: messages.NoticeRecoveryCompleted}, []string{"不是你做的？"}, site + "/recovery"},
		{messages.Message{Notice: messages.NoticeSetupIssued}, []string{"请马上联系管理员"}, ""},
	} {
		got := compose(t, Options{SiteURL: site}, rendered(t, tc.kind, "zh-CN"))
		for _, want := range tc.want {
			if !strings.Contains(got.Text, want) || !strings.Contains(visible(got.HTML), want) {
				t.Errorf("%s: 两份正文都该有 %q\n%s", nameOf(tc.kind), want, got.Text)
			}
		}
		if tc.link != "" && (!strings.Contains(got.Text, tc.link+"\n") || !strings.Contains(got.HTML, `href="`+tc.link+`"`)) {
			t.Errorf("%s: 没有链接 %s\n%s", nameOf(tc.kind), tc.link, got.Text)
		}
		if tc.kind.Purpose == messages.PurposeSetupPassword {
			for _, body := range []string{got.Text, visible(got.HTML)} {
				if !strings.Contains(strings.Join(strings.Fields(body), ""), setupCode) {
					t.Errorf("设定码不全:\n%s", body)
				}
			}
		}
		for _, secret := range []string{"482913", linkSecret, setupCode[:5]} {
			if strings.Contains(got.Subject, secret) {
				t.Errorf("%s: 标题里有码或链接: %s", nameOf(tc.kind), got.Subject)
			}
		}
	}
}

// ⭐ 三种语言说的是同一件事, 两份正文都查。改密码的码只有登录着的人才要得到: 本人没要过就说明有人登录着, ⛔ 不能叫人不用管;
// 改好之后连这一台也退出, 不说「其他设备」。
func TestCompose_改密码的两封信说实情(t *testing.T) {
	code, done := messages.Message{Purpose: PurposePasswordChange}, messages.Message{Notice: messages.NoticePasswordChanged}
	for _, tc := range []struct {
		kind      messages.Message
		locale    string
		want, not string
	}{
		{code, "zh-CN", "不是你在改？说明有人登录着你的账号。去「登录设备」退出不认识的，再改一次密码。", "不用管"},
		{code, "ja", "お心当たりがない場合、ほかの人があなたのアカウントにログインしています。「ログイン中の端末」で心当たりのない端末をログアウトし、パスワードを変更してください。", "無視"},
		{code, "en", "Not you? Someone else is signed in to your account. Go to Signed-in devices, sign out any you don't recognize, then change your password.", "ignore"},
		{done, "zh-CN", "所有设备都已退出登录，要用新密码重新登录。", "其他设备"},
		{done, "ja", "すべての端末からログアウトしました。新しいパスワードでログインし直してください。", "ほかの端末"},
		{done, "en", "All your devices were signed out. Use the new password to sign in again.", "other devices"},
	} {
		got := compose(t, Options{SiteURL: site}, rendered(t, tc.kind, tc.locale))
		for part, body := range map[string]string{"纯文本": got.Text, "HTML": visible(got.HTML)} {
			if !strings.Contains(body, tc.want) || strings.Contains(body, tc.not) {
				t.Errorf("%s %s 的%s: 该有 %q, 不该有 %q\n%s", tc.locale, nameOf(tc.kind), part, tc.want, tc.not, body)
			}
		}
	}
}

// 日文的「不是你做的？」与后面的按钮、或「请联系管理员」连起来是一句话。
func TestCompose_日文的不是你做的连成一句(t *testing.T) {
	for _, n := range []messages.Notice{messages.NoticePasswordChanged, messages.NoticePasswordSet, messages.NoticeRecoveryCompleted} {
		m := rendered(t, messages.Message{Notice: n}, "ja")
		for options, want := range map[Options]string{
			{SiteURL: site}:                "お心当たりがない場合は、すぐに再設定する",
			{Contact: "help@example.test"}: "お心当たりがない場合は、すぐに管理者（help@example.test）にご連絡ください。",
		} {
			got := compose(t, options, m)
			for part, body := range map[string]string{"纯文本": got.Text, "HTML": visible(got.HTML)} {
				if joined := strings.Join(strings.Fields(body), ""); !strings.Contains(joined, want) || strings.Contains(joined, "ありませんか") {
					t.Errorf("%s 的%s: 没有 %q\n%s", n, part, want, body)
				}
			}
		}
	}
}

// 时长是信里给的那个值, 不是写死的。
func TestCompose_时长取自信(t *testing.T) {
	for locale, want := range map[string][2]string{
		"zh-CN": {"15 分钟内有效", "48 小时内有效"}, "ja": {"15 分間有効", "48 時間有効"}, "en": {"Valid for 15 minutes", "Valid for 48 hours"},
	} {
		m := rendered(t, messages.Message{Purpose: messages.PurposeRecoverPassword}, locale)
		m.ValidFor, m.LinkValidFor = 15*time.Minute, 48*time.Hour
		got := compose(t, Options{SiteURL: site}, m)
		for _, w := range want {
			if !strings.Contains(got.Text, w) || !strings.Contains(visible(got.HTML), w) {
				t.Errorf("%s: 没有 %q\n%s", locale, w, got.Text)
			}
		}
	}
	m := rendered(t, messages.Message{Purpose: messages.PurposeSetupPassword}, "en")
	m.ValidFor = time.Hour
	if got := compose(t, Options{}, m); !strings.Contains(got.Text, "Valid for 1 hour ") {
		t.Errorf("英文的单数不对:\n%s", got.Text)
	}
	m.ValidFor = 90 * time.Minute
	if got := compose(t, Options{}, m); !strings.Contains(got.Text, "Valid for 90 minutes ") {
		t.Errorf("不是整小时的应按分钟说:\n%s", got.Text)
	}
}

// 没配前端地址: 没有任何链接与按钮, 说法也不提按钮; 码与文字都在。
func TestCompose_没配前端地址(t *testing.T) {
	for _, locale := range []string{"zh-CN", "ja", "en"} {
		for _, kind := range everyKind() {
			if !isOurs(kind) {
				continue
			}
			m := rendered(t, kind, locale)
			m.Link, m.LinkValidFor = "", 0 // 没配时内核也不给链接
			got := compose(t, Options{}, m)
			for _, body := range []string{got.Text, got.HTML} {
				for _, stray := range []string{"http", "href", "按钮", "ボタン", "button"} {
					if strings.Contains(body, stray) {
						t.Errorf("%s %s: 没有链接可给, 却有 %q", locale, nameOf(kind), stray)
					}
				}
			}
			if m.Code != "" && !strings.Contains(strings.Join(strings.Fields(got.Text), ""), m.Code) {
				t.Errorf("%s %s: 码没了", locale, nameOf(kind))
			}
		}
	}
	// 「不是你改的？」后面原来是按钮, 没有按钮时要说找谁
	if got := compose(t, Options{}, rendered(t, messages.Message{Notice: messages.NoticePasswordChanged}, "zh-CN")); !strings.Contains(got.Text, "不是你改的？请马上联系管理员。") {
		t.Errorf("没说该怎么办:\n%s", got.Text)
	}
}

func TestCompose_联系谁(t *testing.T) {
	issued := messages.Message{Notice: messages.NoticeSetupIssued}
	if got := compose(t, Options{SiteURL: site}, rendered(t, issued, "zh-CN")); !strings.Contains(got.Text, "请马上联系管理员。") || strings.Contains(got.HTML, "mailto:") {
		t.Errorf("没配联系邮箱时应写「请联系管理员」:\n%s", got.Text)
	}
	for locale, want := range map[string]string{
		"zh-CN": "请马上联系管理员（help@example.test）。", "ja": "すぐに管理者（help@example.test）にご連絡ください。", "en": "Contact the administrator (help@example.test) right away.",
	} {
		got := compose(t, Options{SiteURL: site, Contact: "help@example.test"}, rendered(t, issued, locale))
		if !strings.Contains(got.Text, want) || !strings.Contains(got.HTML, `href="mailto:help@example.test"`) {
			t.Errorf("%s: 没有 %q\n%s", locale, want, got.Text)
		}
	}
}

// 信头图片: 配了才有, 另有单独一条纯色 (不认背景图的邮箱看到它)。
func TestCompose_信头图片(t *testing.T) {
	register := rendered(t, messages.Message{Purpose: messages.PurposeRegister}, "zh-CN")
	with := compose(t, Options{HeaderImage: "https://img.example.test/mail/wall.jpg"}, register).HTML
	if !strings.Contains(with, "background-image:url('https://img.example.test/mail/wall.jpg')") {
		t.Error("没有信头图片")
	}
	without := compose(t, Options{}, register).HTML
	if strings.Contains(without, "url(") {
		t.Error("没配图片却有 url()")
	}
	for _, body := range []string{with, without} {
		if !strings.Contains(body, `bgcolor="#07080b"`) || !strings.Contains(body, "background-color:#07080b") {
			t.Error("没有纯色兜底")
		}
	}
}

// 登录名与邮箱是人填的: 里面的 < & " 不能变成标签或跑出属性。
func TestCompose_转义(t *testing.T) {
	const nasty = `a<img src=x onerror=1>&"'@example.test`
	setup := rendered(t, messages.Message{Purpose: messages.PurposeSetupPassword}, "zh-CN")
	setup.Identifier = nasty
	changed := rendered(t, messages.Message{Notice: messages.NoticeEmailChanged}, "ja")
	changed.NewAddress = nasty
	for _, m := range []messages.Message{setup, changed} {
		got := compose(t, Options{SiteURL: site, Contact: `h"<b>@example.test`}, m)
		if strings.Contains(got.HTML, "<img") || strings.Contains(got.HTML, "<b>") || !strings.Contains(got.HTML, "a&lt;img src=x onerror=1&gt;&amp;") {
			t.Errorf("%s: 没有转义", nameOf(m))
		}
		if !strings.Contains(got.Text, nasty) {
			t.Errorf("%s: 纯文本里不该转义:\n%s", nameOf(m), got.Text)
		}
	}
}

// 本站没有的语言 (内核以后加的) 原样用内核的, 不硬塞一种别的。
func TestCompose_没有的语言用内核的(t *testing.T) {
	m := rendered(t, messages.Message{Purpose: messages.PurposeRegister}, "en")
	m.Locale = "ko"
	if got := compose(t, Options{SiteURL: site}, m); got != m {
		t.Errorf("应原样返回: %+v", got)
	}
}
