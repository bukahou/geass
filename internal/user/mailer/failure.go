package mailer

import (
	"context"
	"errors"
	"net"
	"net/textproto"
	"slices"

	"github.com/wneessen/go-mail"
)

// FailureReason 一封信没寄出的原因大类。值存进库里, 不能改名。
type FailureReason string

const (
	FailureUnreachable FailureReason = "unreachable" // 连不上, 或说到一半断了
	FailureAuth        FailureReason = "auth"        // 发信账号没通过认证
	FailureRefused     FailureReason = "refused"     // 发信服务器明说不收
	FailureTimeout     FailureReason = "timeout"
	FailureOther       FailureReason = "other"
)

// AllFailureReasons 全部大类。
func AllFailureReasons() []FailureReason {
	return []FailureReason{FailureUnreachable, FailureAuth, FailureRefused, FailureTimeout, FailureOther}
}

// DeliveryError 没寄出。Err 是原来的错误: ⚠️ 里面常带着收件地址, 只进日志, 不落库、不给页面。
type DeliveryError struct {
	Reason FailureReason
	Err    error
}

func (e *DeliveryError) Error() string { return e.Err.Error() }
func (e *DeliveryError) Unwrap() error { return e.Err }

// reasonOf 投递那一层没说原因的算「其它」。
func reasonOf(err error) FailureReason {
	var failed *DeliveryError
	if errors.As(err, &failed) {
		return failed.Reason
	}
	return FailureOther
}

// authReplies 服务器拒绝登录时的回答 (RFC 4954): 535 凭证不对, 534 / 538 要别的登录方式, 530 没登录, 454 登录服务暂时坏了。
var authReplies = []int{454, 530, 534, 535, 538}

// classify 按错误的类型与服务器回答的代码分类。⛔ 不在错误的文字里找词。
//
// go-mail 投递阶段的错误 (SendError) 不带着它的原因。等到时限的那种仍然认得出: 它接着断开连接, 同样等到了时限, 那个错误并在一起交回来。
func classify(ctx context.Context, err error) FailureReason {
	var (
		network  net.Error
		rejected *mail.SendError
		reply    *textproto.Error
	)
	code := 0
	switch {
	case errors.As(err, &rejected): // 已经登录上了, 在投递
		code = rejected.ErrorCode()
	case errors.As(err, &reply):
		code = reply.Code
	}
	switch {
	case errors.Is(err, mail.ErrPlainAuthNotSupported) || slices.Contains(authReplies, code):
		return FailureAuth
	case code != 0:
		return FailureRefused
	case ctx.Err() != nil || (errors.As(err, &network) && network.Timeout()):
		return FailureTimeout
	default:
		return FailureUnreachable
	}
}
