package mailer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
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

// DeliveryError 没寄出, 带着够排查用的几样: 都取自错误的类型与固定的字段。
//
// ⛔ 不带原来的错误, 也不从它的文字里抹字: 发信库与发信服务器写的句子里常有收件地址, 而 Error() 会进日志
// (内核的 verification.send_failed / email.notify_failed 带着它)。
type DeliveryError struct {
	Reason FailureReason
	// Reply 发信服务器回答的代码, 0 = 没有回答
	Reply int
	// Letter 哪种信, Locale 用的哪种语言
	Letter, Locale string
	// Step 停在哪一步; 空 = 连接或登录那一段, 看 Reply 与 Clues
	Step string
	// Clues 错误的类型、断在哪个网络操作、系统给的说法。服务器回答了代码的就不用它
	Clues []string
}

func (e *DeliveryError) Error() string {
	parts := []string{"reason=" + string(e.Reason)}
	if e.Reply != 0 {
		parts = append(parts, "reply="+strconv.Itoa(e.Reply))
	}
	parts = append(parts, "letter="+e.Letter, "locale="+e.Locale)
	if e.Step != "" {
		parts = append(parts, "step="+strconv.Quote(e.Step))
	}
	if len(e.Clues) > 0 {
		parts = append(parts, "clues="+strconv.Quote(strings.Join(e.Clues, ", ")))
	}
	return strings.Join(parts, " ")
}

// notStarted 还没去连发信服务器就停在 step (地址、配置不对)。
func notStarted(m messages.Message, step string, err error) *DeliveryError {
	return &DeliveryError{Reason: FailureOther, Letter: kindOf(m), Locale: m.Locale, Step: step, Clues: cluesOf(err)}
}

// undelivered 连发信服务器、或投递的途中没成。
func undelivered(ctx context.Context, m messages.Message, err error) *DeliveryError {
	failed := &DeliveryError{Reply: replyOf(err), Letter: kindOf(m), Locale: m.Locale}
	failed.Reason = classify(ctx, err, failed.Reply)
	if sending, ok := errors.AsType[*mail.SendError](err); ok {
		failed.Step = sending.Reason.String() // 库里写死的几句, 不带内容
	}
	if failed.Reply == 0 {
		failed.Clues = cluesOf(err)
	}
	return failed
}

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

// replyOf 发信服务器回答的代码; 没有回答 (没连上、断了、超时) 是 0。
func replyOf(err error) int {
	if sending, ok := errors.AsType[*mail.SendError](err); ok { // 已经登录上了, 在投递
		return sending.ErrorCode()
	}
	if reply, ok := errors.AsType[*textproto.Error](err); ok {
		return reply.Code
	}
	return 0
}

// classify 按错误的类型与服务器回答的代码分类。⛔ 不在错误的文字里找词。
//
// go-mail 投递阶段的错误 (SendError) 不带着它的原因。等到时限的那种仍然认得出: 它接着断开连接, 同样等到了时限, 那个错误并在一起交回来。
func classify(ctx context.Context, err error, reply int) FailureReason {
	network, _ := errors.AsType[net.Error](err)
	switch {
	case errors.Is(err, mail.ErrPlainAuthNotSupported) || slices.Contains(authReplies, reply):
		return FailureAuth
	case reply != 0:
		return FailureRefused
	case ctx.Err() != nil || (network != nil && network.Timeout()):
		return FailureTimeout
	default:
		return FailureUnreachable
	}
}

// plainErrors 只有一句固定文字、类型看不出是什么的错误: 说得出名字。
var plainErrors = []error{
	io.EOF, io.ErrUnexpectedEOF, net.ErrClosed, context.Canceled,
	mail.ErrPlainAuthNotSupported, mail.ErrNoHostname, mail.ErrInvalidPort,
}

// cluesOf 顺着错误一层层看下去, 只取类型名、网络操作名与系统的错误码。⛔ 不取别的文字, 那里面可能有收件地址。
func cluesOf(err error) []string {
	var clues []string
	add := func(clue string) {
		if !slices.Contains(clues, clue) {
			clues = append(clues, clue)
		}
	}
	var walk func(error)
	walk = func(err error) {
		if i := slices.Index(plainErrors, err); i >= 0 {
			add(plainErrors[i].Error())
			return
		}
		switch e := err.(type) {
		case *net.OpError:
			add("net " + e.Op)
		case *net.DNSError:
			add("dns lookup")
		case syscall.Errno: // 系统的说法 (「connection refused」), 每个码固定一句
			add(e.Error())
			return
		}
		switch e := err.(type) {
		case interface{ Unwrap() []error }:
			for _, inner := range e.Unwrap() {
				walk(inner)
			}
		case interface{ Unwrap() error }:
			if inner := e.Unwrap(); inner != nil {
				walk(inner)
				return
			}
			add(fmt.Sprintf("%T", err))
		default:
			add(fmt.Sprintf("%T", err))
		}
	}
	walk(err)
	return clues
}
