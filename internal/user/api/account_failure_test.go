package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"
	"unicode"

	"connectrpc.com/connect"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	userv1 "github.com/bukahou/geass/gen/user/v1"
	"github.com/bukahou/geass/internal/user/service"
)

func explain(t *testing.T, err error, flow flowKind) (*connect.Error, *userv1.AccountFailure) {
	t.Helper()
	var out *connect.Error
	if !errors.As(accountFailure(context.Background(), err, flow), &out) {
		t.Fatalf("不是 Connect 错误: %v", err)
	}
	for _, detail := range out.Details() {
		if value, err := detail.Value(); err == nil {
			if failure, ok := value.(*userv1.AccountFailure); ok {
				return out, failure
			}
		}
	}
	return out, &userv1.AccountFailure{}
}

func hasChinese(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

// ⭐ 内核的每个错误码在每种接口上都写明了对外是什么 (内核加了新码时在这里变红): 带着稳定的 reason, 有给用户看的中文,
// 不带内核的错误文本 (里面可能有数据库的报错)。已登录的接口一律不回 unauthenticated —— 客户端会当成令牌失效。
func TestAccountFailure_每个码都写明(t *testing.T) {
	codes := localaccount.AllCodes()
	if len(codes) < 20 {
		t.Fatalf("内核只报出 %d 个码, 这个检查可能没在检查", len(codes))
	}
	for _, code := range codes {
		if _, known := failureRules[code]; !known {
			t.Errorf("%s 没有写明对外是什么", code)
			continue
		}
		for _, flow := range allFlows {
			out, failure := explain(t, fmt.Errorf("外面又包了一层: %w", localaccount.NewError(code, "SELECT secret FROM users")), flow)
			if failure.GetReason() != string(code) {
				t.Errorf("%s: reason = %q", code, failure.GetReason())
			}
			if !hasChinese(out.Message()) || strings.Contains(out.Message(), "SELECT") {
				t.Errorf("%s: 说法不对: %q", code, out.Message())
			}
			if flow >= flowSignedIn && out.Code() == connect.CodeUnauthenticated {
				t.Errorf("%s: 已登录的接口回了 unauthenticated", code)
			}
			if (code == localaccount.CodeReauthRequired) != (failure.GetReauthMethod() != userv1.ReauthMethod_REAUTH_METHOD_UNSPECIFIED) {
				t.Errorf("%s: 再认证的方式 %v", code, failure.GetReauthMethod())
			}
			if (code == localaccount.CodeThrottled) != (failure.GetRetryAfterSeconds() > 0) {
				t.Errorf("%s: 等待时间 %d 秒", code, failure.GetRetryAfterSeconds())
			}
		}
	}
	for code := range maps.Keys(failureRules) {
		if !strings.Contains(fmt.Sprint(codes), string(code)) {
			t.Errorf("写了一个内核没有的码: %s", code)
		}
	}
}

// 几处不只看码的说法。
func TestAccountFailure_说法(t *testing.T) {
	problem := func(name string, params map[string]int) localaccount.PasswordProblem {
		return localaccount.PasswordProblem{Problem: name, Params: params}
	}
	for name, tc := range map[string]struct {
		err  error
		flow flowKind
		code connect.Code
		want string
	}{
		"登录口令不对":     {localaccount.NewError(localaccount.CodeInvalidCredentials, ""), flowSignIn, connect.CodeUnauthenticated, "用户名或密码不对"},
		"改密时原密码不对":   {localaccount.NewError(localaccount.CodeInvalidCredentials, ""), flowSignedIn, connect.CodePermissionDenied, "原密码不对"},
		"近期认证口令不对":   {localaccount.NewError(localaccount.CodeInvalidCredentials, ""), flowReauth, connect.CodePermissionDenied, "密码不对"},
		"设定码不对":      {localaccount.NewError(localaccount.CodeInvalidCode, ""), flowSetup, connect.CodeInvalidArgument, "登录名或设定码不对, 或设定码已过期"},
		"链接失效":       {localaccount.NewError(localaccount.CodeInvalidCode, ""), flowRecoveryLink, connect.CodeInvalidArgument, "链接已经失效, 请重新申请"},
		"不开放注册":      {localaccount.NewError(localaccount.CodeMethodNotAllowed, ""), flowRegistration, connect.CodePermissionDenied, "现在不开放注册"},
		"第三方账号改密":    {localaccount.NewError(localaccount.CodeMethodNotAllowed, ""), flowSignedIn, connect.CodePermissionDenied, "这个账号不能这样做"},
		"被限, 知道等多久":  {&localaccount.Error{Code: localaccount.CodeThrottled, RetryAfter: 61 * time.Second}, flowSignIn, connect.CodeResourceExhausted, "试得太多了, 过 2 分钟再试"},
		"被限, 不知道等多久": {localaccount.NewError(localaccount.CodeThrottled, ""), flowSignIn, connect.CodeResourceExhausted, "试得太多了, 稍等一会儿再试"},
		"停用":         {service.ErrUserBanned, flowSignIn, connect.CodePermissionDenied, "账号已停用"},
		"账号没了":       {service.ErrUserNotFound, flowSignedIn, connect.CodeNotFound, "账号不存在"},
		"口令好几处不合要求": {&localaccount.Error{Code: localaccount.CodePasswordRejected, Problems: []localaccount.PasswordProblem{
			problem(localaccount.ProblemTooShort, map[string]int{"min": 8}), problem(localaccount.ProblemSameAsIdentifier, nil),
		}}, flowRecovery, connect.CodeInvalidArgument, "新密码太短, 至少 8 位, 不能和用户名或邮箱相同"},
	} {
		if out, _ := explain(t, tc.err, tc.flow); out.Code() != tc.code || out.Message() != tc.want {
			t.Errorf("%s: 得到 %v %q", name, out.Code(), out.Message())
		}
	}
	_, failure := explain(t, &localaccount.Error{Code: localaccount.CodeThrottled, RetryAfter: 1500 * time.Millisecond, Dimension: "account"}, flowSignIn)
	if failure.GetRetryAfterSeconds() != 2 || failure.GetDimension() != "account" {
		t.Errorf("等待要往上取整并说清是哪一维: %v", failure)
	}
	// 该怎么再认证: 应用自己要的按账号种类; 内核要的 (改邮箱) 只会是本站账号
	for want, err := range map[userv1.ReauthMethod]error{
		userv1.ReauthMethod_REAUTH_METHOD_THIRD_PARTY: &service.ReauthRequiredError{Method: service.ReauthThirdParty},
		userv1.ReauthMethod_REAUTH_METHOD_PASSWORD:    localaccount.NewError(localaccount.CodeReauthRequired, ""),
	} {
		if out, failure := explain(t, err, flowSignedIn); failure.GetReauthMethod() != want || failure.GetReason() != "reauth_required" || out.Code() != connect.CodePermissionDenied {
			t.Errorf("要再认证: 得到 %v %v", out.Code(), failure)
		}
	}
	for _, name := range []string{
		localaccount.ProblemTooShort, localaccount.ProblemTooLong, localaccount.ProblemCommon, localaccount.ProblemSameAsIdentifier,
		localaccount.ProblemInvalidCharacters, localaccount.ProblemSameAsCurrent, localaccount.ProblemBreached,
	} {
		if passwordProblemText(problem(name, map[string]int{"min": 8, "max": 128})) == passwordProblemText(problem("something_new", nil)) {
			t.Errorf("%s 没有专门的说法", name)
		}
	}
}

// 不认识的错误是内部错误, 没有 reason (原文由网关换成统一的说法)。
func TestAccountFailure_不认识的错误(t *testing.T) {
	out, failure := explain(t, errors.New("dial tcp 10.0.0.1: refused"), flowSignIn)
	if out.Code() != connect.CodeInternal || failure.GetReason() != "" {
		t.Errorf("得到 %v %v", out.Code(), failure)
	}
}
