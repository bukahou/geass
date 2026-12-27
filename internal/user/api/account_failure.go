package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/service"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// 注册、登录、找回、改密、改邮箱的错误 → Connect 错误 + AccountFailure 详情。
//
// 规则由身份内核裁决, 错误带着它的码; 状态码由这里定, ⛔ 不用内核自带的 HTTPStatus: 它把「口令不对」「要再认证」都给成 401,
// 而已登录的接口回 401, 网页与 iOS 会当成令牌失效, 去续期甚至登出 —— 改密码时输错一次原密码就被踢下线。

// flowKind 出错的是哪一种接口。
type flowKind int

const (
	flowSignIn       flowKind = iota // 没登录: 口令登录
	flowRegistration                 // 没登录: 注册两步
	flowRecovery                     // 没登录: 找回两步, 凭验证码
	flowRecoveryLink                 // 没登录: 找回的第二步, 凭信里的链接
	flowSetup                        // 没登录: 凭设定码设口令
	flowSignedIn                     // 已登录: 改密、改邮箱
	flowReauth                       // 已登录: 近期认证
	flowAdmin                        // 已登录: 管理员建号、发设定码、给「管理员」
)

// allFlows 穷举, 给测试核对每一种接口用。
var allFlows = []flowKind{flowSignIn, flowRegistration, flowRecovery, flowRecoveryLink, flowSetup, flowSignedIn, flowReauth, flowAdmin}

// signedIn 这种接口要登录才能用。
func (f flowKind) signedIn() bool { return f >= flowSignedIn }

// failureRule 一个码对外是什么。
type failureRule struct {
	code connect.Code
	// message 给最终用户看的; 只有 4xx 的会原样显示 (5xx 由网关换成统一的说法)
	message string
	// broken 不该出现的 (配置或数据不对), 记 ERROR
	broken bool
}

var failureRules = map[localaccount.Code]failureRule{
	localaccount.CodeInvalidCredentials:   {code: connect.CodeUnauthenticated, message: "用户名或密码不对"},
	localaccount.CodeThrottled:            {code: connect.CodeResourceExhausted, message: "试得太多了, 稍等一会儿再试"},
	localaccount.CodeAccountDisabled:      {code: connect.CodePermissionDenied, message: "账号已停用"},
	localaccount.CodeAdmissionDenied:      {code: connect.CodePermissionDenied, message: "现在不开放注册"},
	localaccount.CodeInvalidCode:          {code: connect.CodeInvalidArgument, message: "验证码不对或已过期"},
	localaccount.CodeUsernameTaken:        {code: connect.CodeAlreadyExists, message: "用户名已被使用"},
	localaccount.CodeEmailTaken:           {code: connect.CodeAlreadyExists, message: "邮箱已被使用"},
	localaccount.CodePasswordRejected:     {code: connect.CodeInvalidArgument, message: "新密码不合要求"},
	localaccount.CodeInvalidRequest:       {code: connect.CodeInvalidArgument, message: "请求不完整或不合法"},
	localaccount.CodeInvalidUsername:      {code: connect.CodeInvalidArgument, message: "用户名要 3 到 32 位, 只能用字母、数字与 _ . -"},
	localaccount.CodeInvalidEmail:         {code: connect.CodeInvalidArgument, message: "邮箱地址不正确"},
	localaccount.CodeReauthRequired:       {code: connect.CodePermissionDenied, message: "登录有一段时间了, 请先再认证一次"},
	localaccount.CodeFlowExpired:          {code: connect.CodeInvalidArgument, message: "已过期, 请重新来一次"},
	localaccount.CodeMethodNotAllowed:     {code: connect.CodePermissionDenied, message: "这个账号不能这样做"},
	localaccount.CodeActionRequired:       {code: connect.CodeAborted, message: "登录没有完成", broken: true},
	localaccount.CodeSecondFactorRequired: {code: connect.CodeAborted, message: "登录没有完成", broken: true},
	localaccount.CodeChallengeFailed:      {code: connect.CodeInvalidArgument, message: "人机验证没有通过"},
	localaccount.CodeUserNotFound:         {code: connect.CodeNotFound, message: "账号不存在"},
	localaccount.CodeDeliveryUnavailable:  {code: connect.CodeUnavailable, message: "现在发不出邮件, 稍后再试"},
	localaccount.CodeDeliveryFailed:       {code: connect.CodeUnavailable, message: "邮件没发出去, 稍后再试"},
	localaccount.CodeLookupUnavailable:    {code: connect.CodeUnavailable, message: "服务暂时不可用, 稍后再试"},
	localaccount.CodeMisconfigured:        {code: connect.CodeInternal, message: "服务暂时不可用, 稍后再试", broken: true},
}

// shortestRetryAfter 内核没说还要等多久的那一种被限 (口令校验排队超时), 让客户端等这么久。
const shortestRetryAfter = 5 * time.Second

// accountFailure 见文件开头。⛔ 内核的错误文本不对外: 里面可能有数据库的报错。
func accountFailure(ctx context.Context, err error, flow flowKind) error {
	rpcerror.Helper()
	var kernel *localaccount.Error
	switch {
	case errors.As(err, &kernel):
	case errors.Is(err, service.ErrUserBanned):
		kernel = &localaccount.Error{Code: localaccount.CodeAccountDisabled}
	case errors.Is(err, service.ErrUserNotFound):
		kernel = &localaccount.Error{Code: localaccount.CodeUserNotFound}
	default:
		return internalErr(ctx, err)
	}
	rule, known := failureRules[kernel.Code]
	if !known { // 内核新加了码: 先按内部错误, 穷举测试会变红
		return internalErr(ctx, err)
	}
	if rule.broken {
		slog.ErrorContext(ctx, "账号流程走到了不该出现的结果", "reason", string(kernel.Code), "err", err)
	}

	var out *connect.Error
	switch rule.code {
	case connect.CodeInternal:
		errors.As(rpcerror.InternalMasked(ctx, err, rule.message), &out)
	case connect.CodeUnavailable:
		errors.As(rpcerror.UnavailableMasked(ctx, err, rule.message), &out)
	default:
		out = connect.NewError(codeFor(rule.code, kernel.Code, flow), errors.New(messageFor(rule.message, kernel, flow)))
	}
	detailed := failureDetail(kernel)
	if kernel.Code == localaccount.CodeReauthRequired {
		detailed.ReauthMethod = reauthMethodFor(err)
	}
	if detail, derr := connect.NewErrorDetail(detailed); derr == nil {
		out.AddDetail(detail)
	}
	return out
}

// codeFor 已登录的接口不回 unauthenticated (理由见文件开头)。
func codeFor(code connect.Code, reason localaccount.Code, flow flowKind) connect.Code {
	if flow.signedIn() && reason == localaccount.CodeInvalidCredentials {
		return connect.CodePermissionDenied
	}
	return code
}

func messageFor(message string, kernel *localaccount.Error, flow flowKind) string {
	switch {
	case kernel.Code == localaccount.CodeInvalidCredentials && flow == flowSignedIn:
		return "原密码不对"
	case kernel.Code == localaccount.CodeInvalidCredentials && flow == flowReauth:
		return "密码不对"
	case kernel.Code == localaccount.CodeInvalidCode && flow == flowSetup:
		return "登录名或设定码不对, 或设定码已过期"
	case kernel.Code == localaccount.CodeInvalidCode && flow == flowRecoveryLink:
		return "链接已经失效, 请重新申请"
	case kernel.Code == localaccount.CodeMethodNotAllowed && flow == flowRegistration:
		return failureRules[localaccount.CodeAdmissionDenied].message
	case kernel.Code == localaccount.CodeReauthRequired && flow == flowAdmin:
		// 网页自己弹小窗; 没有小窗的客户端 (iOS) 只显示这一句, 所以说得出能怎么办
		return "登录有一段时间了, 请退出后重新登录一次, 再来做这件事"
	case kernel.Code == localaccount.CodeThrottled && kernel.RetryAfter > 0:
		return fmt.Sprintf("试得太多了, 过 %d 分钟再试", int(math.Ceil(kernel.RetryAfter.Minutes())))
	case kernel.Code == localaccount.CodePasswordRejected && len(kernel.Problems) > 0:
		texts := make([]string, len(kernel.Problems))
		for i, p := range kernel.Problems {
			texts[i] = passwordProblemText(p)
		}
		return "新密码" + strings.Join(texts, ", ")
	default:
		return message
	}
}

func passwordProblemText(p localaccount.PasswordProblem) string {
	switch p.Problem {
	case localaccount.ProblemTooShort:
		return fmt.Sprintf("太短, 至少 %d 位", p.Params["min"])
	case localaccount.ProblemTooLong:
		return fmt.Sprintf("太长, 最多 %d 位", p.Params["max"])
	case localaccount.ProblemCommon:
		return "太常见"
	case localaccount.ProblemSameAsIdentifier:
		return "不能和用户名或邮箱相同"
	case localaccount.ProblemInvalidCharacters:
		return "里有不能用的字符"
	case localaccount.ProblemSameAsCurrent:
		return "不能和现在的相同"
	case localaccount.ProblemBreached:
		return "出现在已泄露的密码里"
	default:
		return "不合要求"
	}
}

// reauthMethodFor 该怎么再认证。内核自己报的 (改邮箱) 只会是本站账号, 用密码。
func reauthMethodFor(err error) userv1.ReauthMethod {
	if required := new(service.ReauthRequiredError); errors.As(err, &required) {
		return reauthMethods[required.Method]
	}
	return userv1.ReauthMethod_REAUTH_METHOD_PASSWORD
}

var reauthMethods = map[service.ReauthMethod]userv1.ReauthMethod{
	service.ReauthPassword:   userv1.ReauthMethod_REAUTH_METHOD_PASSWORD,
	service.ReauthThirdParty: userv1.ReauthMethod_REAUTH_METHOD_THIRD_PARTY,
}

func failureDetail(kernel *localaccount.Error) *userv1.AccountFailure {
	out := &userv1.AccountFailure{Reason: string(kernel.Code), Dimension: string(kernel.Dimension)}
	if kernel.Code == localaccount.CodeThrottled {
		wait := kernel.RetryAfter
		if wait <= 0 {
			wait = shortestRetryAfter
		}
		out.RetryAfterSeconds = int32(max(1, math.Ceil(wait.Seconds())))
	}
	for _, p := range kernel.Problems {
		problem := &userv1.PasswordProblem{Problem: p.Problem}
		for name, value := range p.Params {
			if problem.Params == nil {
				problem.Params = map[string]int32{}
			}
			problem.Params[name] = int32(value)
		}
		out.Problems = append(out.Problems, problem)
	}
	return out
}
