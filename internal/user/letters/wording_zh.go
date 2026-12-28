package letters

import (
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var chinese = language{
	tag:       "zh-CN",
	font:      "-apple-system,BlinkMacSystemFont,'PingFang SC','Noto Sans CJK SC','Microsoft YaHei',Arial,sans-serif",
	codeLabel: "验证码", setupCodeLabel: "设定码", identifierLabel: "登录名", newAddressLabel: "新邮箱",
	validFor: func(d time.Duration) string {
		if hours, whole := wholeHours(d); whole {
			return fmt.Sprintf("%d 小时内有效", hours)
		}
		return fmt.Sprintf("%d 分钟内有效", int(d/time.Minute))
	},
	once:      "只能用一次",
	automatic: "这封信由 Geass 自动发出，回复收不到。", openSite: "打开 Geass",
	contactNow: "请马上联系管理员{contact}。", contactOpen: "（", contactClose: "）",

	letters: map[letterKind]wording{
		code(messages.PurposeRegister): {
			Subject: "注册验证码", Heading: [2]string{"还差一步，", "验证一下邮箱"},
			Lead: "在注册页面填上这个验证码，再设一个密码，账号就建好了。",
			Foot: "不是你在注册？不用管这封信，没有验证码建不了账号。",
		},
		code(messages.PurposeRecoverPassword): {
			Subject: "重设密码", Heading: [2]string{"设一个", "新密码"},
			Lead:            "点按钮，直接去设新密码。",
			LeadWithoutLink: "在申请找回的页面填上这个验证码，就能设新密码。",
			Button:          "设新密码",
			WithoutButton:   "按钮打不开的话，在申请找回的页面填这个验证码：",
			Foot:            "不是你申请的？不用管这封信，密码不会变。",
		},
		code(messages.PurposeChangeEmail): {
			Subject: "验证新邮箱", Heading: [2]string{"确认一下", "这个新邮箱"},
			Lead: "在「账号与安全」里填上这个验证码，以后就用这个地址登录和收信。",
			Foot: "不是你在改？不用管这封信，没有验证码换不了。",
		},
		code(PurposePasswordChange): {
			Subject: "改密码验证码", Heading: [2]string{"确认一下", "是你本人"},
			Lead: "在「账号与安全」里填上这个验证码，再设一个新密码。",
			Foot: "不是你在改？说明有人登录着你的账号。去「登录设备」退出不认识的，再改一次密码。",
		},
		code(messages.PurposeSetupPassword): {
			Subject: "给你的账号设密码", Heading: [2]string{"给你的账号", "设一个密码"},
			Lead:   "管理员给你发了设定码。打开设定页面，填上登录名和设定码，就能设密码。",
			Button: "打开设定页面",
			Foot:   "没想到会收到这封信？请联系管理员{contact}。",
		},

		notice(messages.NoticeExistingAccount): {
			Subject: "有人用你的邮箱注册", Heading: [2]string{"这个邮箱", "已经有账号了"},
			Lead:   "有人想用这个地址注册。没有建新账号，你原来的账号也没有变。",
			Button: "去登录", More: "忘了密码",
			Foot: "不是你？不用管这封信。",
		},
		notice(messages.NoticeEmailChanged): {
			Subject: "账号的邮箱已更改", Heading: [2]string{"账号的邮箱", "已经换了"},
			Lead: "以后的信会发到新地址，这个地址不能再用来登录。",
			Foot: "不是你改的？请马上联系管理员{contact}。",
		},
		notice(messages.NoticePasswordChanged): {
			Subject: "密码已修改", Heading: [2]string{"密码", "已经改了"},
			Lead:  "所有设备都已退出登录，要用新密码重新登录。",
			Alert: "不是你改的？", Button: "马上重设密码",
		},
		notice(messages.NoticePasswordSet): {
			Subject: "密码已设好", Heading: [2]string{"密码设好了，", "可以登录了"},
			Lead:  "以后用登录名和这个密码登录。",
			Alert: "不是你设的？", Button: "马上重设密码",
		},
		notice(messages.NoticeRecoveryCompleted): {
			Subject: "密码已重设", Heading: [2]string{"新密码", "已经生效"},
			Lead:  "刚刚通过「找回密码」重设了密码，之前登录的设备都已退出。",
			Alert: "不是你做的？", Button: "马上重设密码",
		},
		notice(messages.NoticeSetupIssued): {
			Subject: "管理员发起了密码重置", Heading: [2]string{"管理员发起了", "密码重置"},
			Lead: "你会另外收到一个设定码，凭它设新密码。",
			Foot: "没有请人重置过？请马上联系管理员{contact}。",
		},
	},
}
