package service

import "context"

// MailShare 这封信算在哪一份全站名额里 (各份上限相同、互不相干, 理由见 identitykernel 的 mailQuota)。
type MailShare string

const (
	// SharedMail 没另说的: 注册与换邮箱, 收信的地址是人随便填的
	SharedMail MailShare = ""
	// RecoveryMail 找回密码: 不登录就能申请
	RecoveryMail MailShare = "recovery"
	// PasswordChangeMail 登录着的人改密码
	PasswordChangeMail MailShare = "password_change"
)

type mailShareKey struct{}

// WithMailShare 在返回的 ctx 上发的信算在 share 里。内核的计数存储只见得到键, 见不到是哪种信, 由这里带过去。
func WithMailShare(ctx context.Context, share MailShare) context.Context {
	return context.WithValue(ctx, mailShareKey{}, share)
}

// MailShareFrom 见 WithMailShare。
func MailShareFrom(ctx context.Context) MailShare {
	share, _ := ctx.Value(mailShareKey{}).(MailShare)
	return share
}
