// error_response.go 负责【错误的分层】: 同一个内部错误, 对用户和对运维给出不同的东西。
//
// # 为什么需要分层
//
// 把错误原文直接写进响应体的后果 (以请求体 {"id":"不是数字"} 为例):
//
//	→ {"message":"can't decode JSON body: json: cannot unmarshal string into
//	   Go struct field XxxInput.id of type int64"}
//
// 泄漏了后端语言、内部 struct 名与字段类型; 而前端是 setError(e.message) 原样显示,
// 所以这段话会直接出现在用户的注册框里。
//
// 5xx 更严重 —— 生产日志里真实出现过的错误文本:
//
//	Post "http://geass-favorite.geass-v3.svc:9004/favorite.v1.FavoriteService/List":
//	context deadline exceeded
//
// 内部集群 DNS、端口、gRPC 方法名, 一并进用户浏览器。
//
// # 分层规则
//
//	5xx  → 固定通用文案 + traceId。细节【只进日志】。
//	4xx  → 保留下游的中文业务文案 (如"anime 未找到"/"用户名或密码错误"), 它们本就是写给用户的;
//	       但参数绑定错误是 Go 运行时文本, 需要翻译。
//
// traceId 是这套分层能成立的关键: 它让"不泄漏细节"和"可排查"不再互相矛盾 ——
// 用户把 traceId 报给运维, 运维直接在 APM 里跳到这一次调用链。
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/trace"

	gatewayapi "github.com/bukahou/geass/gen/openapi"
	apiv2 "github.com/bukahou/geass/gen/openapi/v2"
	userv1 "github.com/bukahou/geass/gen/user/v1"
)

// serverErrorMessage 是所有 5xx 对外的统一文案。
//
// 刻意不区分 500/502/503/504: 对用户而言这几种没有行为差异 (都是"重试或稍后再来"),
// 而区分它们只会把内部拓扑透露出去 —— 504 等于告诉对方"这里有个上游超时了"。
const serverErrorMessage = "服务暂时不可用, 请稍后重试"

// userMessage 返回【给最终用户看】的错误文案。
//
// 5xx 一律固定文案; 其余透传下游的中文业务文案。
func userMessage(status int, err error) string {
	if status >= 500 {
		return serverErrorMessage
	}
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// reauthMethods 该怎么再认证 → 对外的写法 (取值与 v2 契约的 ReauthMethod 相同)。
var reauthMethods = map[userv1.ReauthMethod]string{
	userv1.ReauthMethod_REAUTH_METHOD_PASSWORD:    string(apiv2.ReauthMethodPassword),
	userv1.ReauthMethod_REAUTH_METHOD_THIRD_PARTY: string(apiv2.ReauthMethodThirdParty),
}

// explainAccountFailure 登录、注册、找回、改密这些接口没成功时, 下游在错误上附了结构化说明: 写成 reason、problems、
// reauthMethod 与 Retry-After。没有附的不动。⭐ 5xx 也照写 reason: 它是固定的几个词 (如 delivery_unavailable), 不含内部细节。
func explainAccountFailure(h http.Header, body *gatewayapi.Error, err error) {
	failure := accountFailureOf(err)
	if failure == nil {
		return
	}
	reason := failure.GetReason()
	body.Reason = &reason
	if wait := failure.GetRetryAfterSeconds(); wait > 0 && h.Get("Retry-After") == "" {
		h.Set("Retry-After", strconv.Itoa(int(wait)))
	}
	if method, ok := reauthMethods[failure.GetReauthMethod()]; ok {
		body.ReauthMethod = &method
	}
	if len(failure.GetProblems()) == 0 {
		return
	}
	problems := make([]gatewayapi.PasswordProblem, len(failure.GetProblems()))
	for i, p := range failure.GetProblems() {
		problems[i].Problem = p.GetProblem()
		if params := p.GetParams(); len(params) > 0 {
			problems[i].Params = &params
		}
	}
	body.Problems = &problems
}

func accountFailureOf(err error) *userv1.AccountFailure {
	var e *connect.Error
	if !errors.As(err, &e) {
		return nil
	}
	for _, detail := range e.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if failure, ok := value.(*userv1.AccountFailure); ok {
				return failure
			}
		}
	}
	return nil
}

// bindErrorMessage 把参数绑定失败翻译成用户能看懂、且不含内部细节的文案。
//
// 能认出字段名时给出具体字段 (对用户有用: 知道改哪个); 认不出时给通用文案。
// 字段名从错误的结构里取 (errors.As), ⛔ 不解析报错原文;
// 无论哪种都【不回落到 err.Error()】—— 那正是泄漏的来源 (原文带内部 struct 名与 Go 类型)。
func bindErrorMessage(err error) string {
	if name := badParamName(err); name != "" {
		return "参数 " + name + " 格式不正确"
	}
	return "请求参数格式不正确"
}

// badParamName 取出错的参数名: JSON 请求体取字段路径的最后一段 (UnmarshalTypeError.Field 用的是
// JSON 键名), 查询 / 路径参数取生成代码给出的参数名 (两份契约的生成物各有一组同名类型)。
func badParamName(err error) string {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field != "" {
		return typeErr.Field[strings.LastIndex(typeErr.Field, ".")+1:]
	}
	var format *gatewayapi.InvalidParamFormatError
	if errors.As(err, &format) {
		return format.ParamName
	}
	var required *gatewayapi.RequiredParamError
	if errors.As(err, &required) {
		return required.ParamName
	}
	var v2Format *apiv2.InvalidParamFormatError
	if errors.As(err, &v2Format) {
		return v2Format.ParamName
	}
	var v2Required *apiv2.RequiredParamError
	if errors.As(err, &v2Required) {
		return v2Required.ParamName
	}
	return ""
}

// traceIDFromContext 取当前 span 的 TraceID; 没有 span 时返回空串。
//
// 空串在响应里会被 omitempty 略去, 所以未启用 OTel 的环境 (本地开发) 不会
// 出现一个空的 traceId 字段。
func traceIDFromContext(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.HasTraceID() {
		return ""
	}
	return sc.TraceID().String()
}
