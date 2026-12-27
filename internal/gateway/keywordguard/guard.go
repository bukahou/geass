// Package keywordguard 是带关键词的请求在调下游之前要过的一关: 关键词的长度, 与同一来源的搜索频率。
//
// v2 的 BFF 在 strict 中间件里调 Check。哪些请求带关键词只在 keywordOf 一处认定;
// 没带关键词的请求 (普通浏览) 直接放行, 不计次。
package keywordguard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"unicode/utf8"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/internal/gateway/middleware"
	"github.com/bukahou/geass/internal/gateway/sourcelimit"
	"github.com/bukahou/geass/pkg/clientsource"
)

// KeywordMaxLength 搜索关键词最多几个字 (按字符数, 与 OpenAPI 的 maxLength 同一算法)。
//
// 取 200: 比片库里最长的标题宽, 整条标题粘贴进来仍搜得到。
// ⚠️ 契约 (api/openapi/gateway-v2.yaml) 里写的是同一个数, 有测试对着。
const KeywordMaxLength = 200

// Guard 由 NewGuard 构造, 整个网关共用一个 (各入口的次数算在一起)。
type Guard struct {
	limiter *sourcelimit.Limiter
}

// NewGuard 每个来源平均每分钟最多 perMinute 次搜索, 允许一口气连着 burst 次。
func NewGuard(perMinute, burst int, opts ...sourcelimit.Option) *Guard {
	return &Guard{limiter: sourcelimit.NewLimiter(sourcelimit.Quota{PerMinute: perMinute, Burst: burst}, sourcelimit.Notes{
		// ⛔ 不记关键词
		Denied: "搜索过于频繁, 已拒绝", DeniedEvent: "search.rate_limited",
		Unresolved: "取不到来源 IP, 没登录的搜索这段时间不限频率", UnresolvedEvent: "search.rate_limit_source_unresolved",
	}, opts...)}
}

// sourceOf 这次请求算谁的: 登录的按用户编号 (网关验签后注入的), 没登录的按来源 IP。取不到返回空串。
func sourceOf(r *http.Request) string {
	if userID := r.Header.Get(middleware.MetadataKeyUserID); userID != "" {
		return "user:" + userID
	}
	address, err := clientsource.Lookup(r)
	if err != nil {
		return ""
	}
	return "ip:" + clientsource.KeyOf(address)
}

// Check 请求带关键词时检查长度与频率; 返回的错误交给网关统一的错误出口 (400 / 429)。
// 太频繁时另设 Retry-After (秒)。先看长度: 超长的不会走到下游, 不占次数。
func (g *Guard) Check(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) error {
	keyword := keywordOf(request)
	if keyword == "" {
		return nil
	}
	if utf8.RuneCountInString(keyword) > KeywordMaxLength {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("搜索词太长, 最多 %d 个字", KeywordMaxLength))
	}
	wait := g.limiter.Admit(ctx, sourceOf(r))
	if wait <= 0 {
		return nil
	}
	sourcelimit.SetRetryAfter(w.Header(), wait)
	return connect.NewError(connect.CodeResourceExhausted, errors.New("搜得太快了, 过几秒再试"))
}

// keywordOf 取出请求里会交给下游去匹配的关键词; 没带返回空串。
//
// 按契约的约定认: 查询参数叫 q, 或请求体里叫 keyword。用反射而不是逐个类型登记,
// 新增带关键词的接口自动受保护, 不会因为忘了登记而漏掉。
func keywordOf(request any) string {
	if q := textField(request, "Params", "Q"); q != "" {
		return q
	}
	return textField(request, "Body", "Keyword")
}

// textField 顺着字段名取一个字符串 (中间与末尾都可以是指针); 没有这个字段、是 nil 或不是字符串, 返回空串。
func textField(request any, path ...string) string {
	value := reflect.ValueOf(request)
	for _, name := range path {
		if value = reflect.Indirect(value); value.Kind() != reflect.Struct {
			return ""
		}
		value = value.FieldByName(name)
	}
	if value = reflect.Indirect(value); value.Kind() != reflect.String {
		return ""
	}
	return value.String()
}
