package mailer

import (
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/geass/internal/user/letters"
)

// kindOf 这是哪一种信, 给日志与寄信记录用: 通知的种类, 或验证码的用途。值存进库里, 格式不能改。
func kindOf(m messages.Message) string {
	if m.Notice != "" {
		return noticeKind(m.Notice)
	}
	return codeKind(m.Purpose)
}

func noticeKind(n messages.Notice) string { return "notice:" + string(n) }
func codeKind(p messages.Purpose) string  { return "code:" + string(p) }

// letterNames 每种信在后台页面上叫什么。
var letterNames = map[string]string{
	codeKind(messages.PurposeRegister):           "注册的验证码",
	codeKind(messages.PurposeRecoverPassword):    "找回密码",
	codeKind(messages.PurposeChangeEmail):        "换邮箱的验证码",
	codeKind(messages.PurposeSetupPassword):      "设定码",
	codeKind(letters.PurposePasswordChange):      "改密码的验证码",
	codeKind(messages.PurposeConfirmIdentity):    "确认本人的验证码",
	codeKind(messages.PurposeConfirmEmailChange): "换邮箱时发到旧邮箱的确认码",
	codeKind(messages.PurposeSignIn):             "登录的验证码",

	noticeKind(messages.NoticeExistingAccount):          "通知：有人用你的邮箱注册",
	noticeKind(messages.NoticeEmailChanged):             "通知：邮箱换了",
	noticeKind(messages.NoticePasswordChanged):          "通知：密码改了",
	noticeKind(messages.NoticePasswordSet):              "通知：设了密码",
	noticeKind(messages.NoticeRecoveryCompleted):        "通知：找回完成",
	noticeKind(messages.NoticeSetupIssued):              "通知：发了设定码",
	noticeKind(messages.NoticeAccountDeleted):           "通知：账号注销了",
	noticeKind(messages.NoticeSecondFactorEnabled):      "通知：开了两步验证",
	noticeKind(messages.NoticeSecondFactorDisabled):     "通知：关了两步验证",
	noticeKind(messages.NoticeSecondFactorReset):        "通知：两步验证重置了",
	noticeKind(messages.NoticeRecoveryCodesRegenerated): "通知：恢复码换了",
	noticeKind(messages.NoticePasskeyAdded):             "通知：加了通行密钥",
	noticeKind(messages.NoticePasskeyRemoved):           "通知：去掉了通行密钥",
}

// LetterName kind 这种信叫什么; 没列的 (以前记下、现在已经没有的种类) 说「其它信」。
func LetterName(kind string) string {
	if name, listed := letterNames[kind]; listed {
		return name
	}
	return "其它信"
}

var reasonNames = map[FailureReason]string{
	FailureUnreachable: "连不上发信服务器",
	FailureAuth:        "发信账号没通过认证",
	FailureRefused:     "发信服务器拒收",
	FailureTimeout:     "等发信服务器超时",
	FailureOther:       "其它原因",
}

// Name 这一类原因在后台页面上怎么说。
func (r FailureReason) Name() string {
	if name, listed := reasonNames[r]; listed {
		return name
	}
	return reasonNames[FailureOther]
}
