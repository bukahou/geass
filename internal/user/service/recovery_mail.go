package service

import "context"

type recoveryMailKey struct{}

// WithRecoveryMail 在返回的 ctx 上发的信是「找回密码」。内核的计数存储只见得到键, 见不到是哪种信, 由这里带过去 (见 identitykernel 的 mailQuota)。
func WithRecoveryMail(ctx context.Context) context.Context {
	return context.WithValue(ctx, recoveryMailKey{}, true)
}

// IsRecoveryMail 这个 ctx 上发的是不是找回密码的信。
func IsRecoveryMail(ctx context.Context) bool {
	marked, _ := ctx.Value(recoveryMailKey{}).(bool)
	return marked
}
