package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/trace"

	gatewayapi "github.com/bukahou/geass/gen/openapi"
	apiv2 "github.com/bukahou/geass/gen/openapi/v2"
)

// leakySamples 是【真实发生过】的错误文本, 不是编造的。
//
//   - 第一条来自生产日志 (gateway 调 favorite 超时), 含内部集群 DNS、端口、gRPC 方法名
//   - 第二条来自实测 curl 的响应体, 含后端语言与内部 struct 名
//   - 第三条是 2026-08-28 那次注册全线 500 的 DB 报错形态
var leakySamples = []struct {
	name    string
	err     error
	secrets []string // 这些片段【绝不允许】出现在给用户的文案里
}{
	{
		name: "下游超时暴露集群内部地址",
		err: connect.NewError(connect.CodeDeadlineExceeded, errors.New(
			`Post "http://geass-favorite.geass-v3.svc:9004/favorite.v1.FavoriteService/List": context deadline exceeded`)),
		secrets: []string{"geass-favorite", "geass-v3.svc", "9004", "FavoriteService"},
	},
	{
		name: "反序列化错误暴露内部 struct",
		err: errors.New(
			"can't decode JSON body: json: cannot unmarshal string into Go struct field AnimeDetailInput.id of type int64"),
		secrets: []string{"AnimeDetailInput", "Go struct", "int64", "unmarshal"},
	},
	{
		name:    "DB 错误暴露表结构",
		err:     connect.NewError(connect.CodeInternal, errors.New(`Error 1265: Data truncated for column 'auth_type' at row 1`)),
		secrets: []string{"auth_type", "1265", "column"},
	},
}

// TestUserMessageDoesNotLeakInternals 是本次修复的【核心断言】。
//
// 反向验证过: 把 userMessage 换回修复前的实现 (直接返回 ce.Message()) 时,
// 第一条和第三条用例会失败 —— 说明这条测试真的在守东西, 不是摆设。
func TestUserMessageDoesNotLeakInternals(t *testing.T) {
	for _, c := range leakySamples {
		t.Run(c.name, func(t *testing.T) {
			got := userMessage(500, c.err)
			for _, secret := range c.secrets {
				if strings.Contains(got, secret) {
					t.Errorf("给用户的文案里出现了内部细节 %q\n  完整文案: %s", secret, got)
				}
			}
			if got != serverErrorMessage {
				t.Errorf("5xx 应返回固定文案 %q, 实际 %q", serverErrorMessage, got)
			}
		})
	}
}

// TestBindErrorMessageDoesNotLeakInternals 同上, 针对 400 参数绑定这条路径。
//
// 4xx 不能照搬 5xx 的"一律固定文案"策略: 用户需要知道【哪个参数】错了。
// 所以这里既要断言不泄漏, 也要断言仍然有用 (点出字段名)。
func TestBindErrorMessageDoesNotLeakInternals(t *testing.T) {
	// 用真的 JSON 反序列化错误 (与生成代码的包装方式一致), ⛔ 不手拼报错原文
	var in struct {
		ID int64 `json:"id"`
	}
	jsonErr := json.Unmarshal([]byte(`{"id":"abc"}`), &in)
	err := fmt.Errorf("can't decode JSON body: %w", jsonErr)
	got := bindErrorMessage(err)

	for _, secret := range []string{"AnimeDetailInput", "Go struct", "int64", "json:"} {
		if strings.Contains(got, secret) {
			t.Errorf("文案里出现内部细节 %q: %s", secret, got)
		}
	}
	// 仍然要对用户有用: 认得出是哪个字段
	if !strings.Contains(got, "id") {
		t.Errorf("文案应指出出错的字段名, 实际: %s", got)
	}
	t.Logf("翻译结果: %s", got)
}

// TestBindErrorMessageFallsBackSafely 认不出字段名时也不能回落到原文。
//
// 这是最容易写错的地方: 一个 `return err.Error()` 的兜底分支就能让上面
// 所有断言失去意义 —— 攻击者只要构造一个匹配不上正则的错误即可绕过。
func TestBindErrorMessageFallsBackSafely(t *testing.T) {
	weird := errors.New("某种没见过的绑定错误 /etc/passwd root:x:0:0 内部细节")
	got := bindErrorMessage(weird)
	if strings.Contains(got, "/etc/passwd") || strings.Contains(got, "root:x") {
		t.Errorf("兜底分支把原始错误透了出去: %s", got)
	}
	t.Logf("兜底文案: %s", got)
}

// TestUserMessageKeepsBusinessTextFor4xx 验证【没有矫枉过正】。
//
// 下游的 4xx 文案本来就是写给用户的中文 ("anime 未找到"/"用户名或密码错误"),
// 如果一并换成通用文案, 用户就不知道自己是密码错了还是账号不存在了 —— 那是把
// 一个安全问题修成了一个体验问题。
func TestUserMessageKeepsBusinessTextFor4xx(t *testing.T) {
	for _, want := range []string{"anime 未找到", "用户名或密码错误", "缺少 Authorization: Bearer <token>"} {
		err := connect.NewError(connect.CodeNotFound, errors.New(want))
		if got := userMessage(404, err); got != want {
			t.Errorf("4xx 业务文案被改写: 得到 %q, 期望 %q", got, want)
		}
	}
}

// TestTraceIDFromContext 覆盖有 span 与无 span 两种情形。
//
// 无 span 必须返回空串而不是零值 TraceID 的字符串形式 ("000...0") ——
// 后者会作为一个看起来合法、实则查不到任何东西的 ID 发给用户。
func TestTraceIDFromContext(t *testing.T) {
	if got := traceIDFromContext(context.Background()); got != "" {
		t.Errorf("无 span 时应返回空串, 实际 %q", got)
	}

	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled,
	}))
	if got := traceIDFromContext(ctx); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("traceId = %q, 期望 4bf92f3577b34da6a3ce929d0e0e4736", got)
	}
}

// TestServerErrorMessageIsUseless 是一条【反直觉但必要】的断言:
// 通用文案本身不能携带任何可用于推断内部结构的信息。
func TestServerErrorMessageIsUseless(t *testing.T) {
	for _, forbidden := range []string{"http", "svc", "sql", "SQL", "gorm", "connect", "grpc", ".go"} {
		if strings.Contains(strings.ToLower(serverErrorMessage), strings.ToLower(forbidden)) {
			t.Errorf("通用文案里含技术词 %q: %s", forbidden, serverErrorMessage)
		}
	}
}

// 查询 / 路径参数的绑定失败: 参数名取自生成代码的错误类型 (v1 与 v2 各一组)。
func TestBindErrorMessageParamName(t *testing.T) {
	for _, err := range []error{
		&gatewayapi.InvalidParamFormatError{ParamName: "page", Err: errors.New("strconv: bad")},
		&apiv2.InvalidParamFormatError{ParamName: "limit", Err: errors.New("strconv: bad")},
		&apiv2.RequiredParamError{ParamName: "mediaType"},
	} {
		got := bindErrorMessage(err)
		if !strings.Contains(got, "参数 ") || strings.Contains(got, "strconv") {
			t.Errorf("应点出参数名且不带原文, 实际 %q", got)
		}
	}
}
