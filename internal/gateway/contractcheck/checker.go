// Package contractcheck 在运行时按 OpenAPI 契约校验请求: 必填、类型、范围、长度、枚举、格式。
//
// 挂在限量、跨域、鉴权之后, 路由分发之前: 没有权限的请求到不了这里。
//
// 三档 (Mode): 不校验 / 只记日志、照常处理 / 记日志并回 400。只记日志这一档不改变任何请求与回答 ——
// 校验在请求的副本上做, 处理函数拿到的请求体与没有校验时读到的一样 (包括读到一半出错)。
//
// ⛔ 请求里的值 (密码、搜索词、标题) 不进日志, 也不进给调用方的说明: 校验库的报错原文带着出错的值,
// 这里只取它的结构 (哪个参数、违反了契约的哪一条), 见 violation.go。
package contractcheck

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
)

// ErrorWriter 按网关统一的错误形状回答调用方。
type ErrorWriter func(w http.ResponseWriter, r *http.Request, err error)

// Checker 由 New 构造。
type Checker struct {
	mode     Mode
	validate *validator // nil = 不校验
	reject   ErrorWriter
	report   *reporter
	logger   *slog.Logger
	// largeSlots 同时在校验的大请求体个数, 见 largeBody
	largeSlots chan struct{}
}

// largeBody 请求体超过这么多字节时排队校验, 同时最多 maxLargeChecks 个。
//
// 校验要把 JSON 整个解成 map 与切片: 1 MiB 塞满数组元素时一次占几十 MB, 十几个同时来就超过网关的内存上限。
const (
	largeBody      = 64 << 10
	maxLargeChecks = 2
)

// New 解析契约并构造 Checker。
//
// 契约解析不了: enforce 返回错误 (要求拦截却拦不了, 不能装作在拦); log 记 ERROR 并返回一个什么都不校验的
// Checker —— 只留日志的功能坏了不影响对外服务。
func New(contract []byte, mode Mode, reject ErrorWriter, logger *slog.Logger) (*Checker, error) {
	c := &Checker{mode: mode, reject: reject, report: newReporter(logger), logger: logger,
		largeSlots: make(chan struct{}, maxLargeChecks)}
	if mode == ModeOff {
		return c, nil
	}
	validate, err := newValidator(contract)
	if err != nil {
		if mode == ModeEnforce {
			return nil, fmt.Errorf("解析契约失败: %w", err)
		}
		logger.Error("契约解析失败, 请求不按契约校验", "event", "gateway.contract_check_unavailable", "err", err)
		return c, nil
	}
	c.validate = validate
	return c, nil
}

// Enabled 报告是否真的在校验。
func (c *Checker) Enabled() bool { return c.validate != nil }

// Run 定期写出合并计数的日志, 直到 ctx 结束。
func (c *Checker) Run(ctx context.Context) { c.report.run(ctx) }

// Flush 写出还没写的计数。进程退出前调一次。
func (c *Checker) Flush() { c.report.flush() }

// Handler 包装 next。
func (c *Checker) Handler(next http.Handler) http.Handler {
	if c.validate == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		violations := c.violationsOf(r)
		if len(violations) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		if c.mode == ModeEnforce {
			c.reject(w, r, connect.NewError(connect.CodeInvalidArgument, errors.New(violations[0].message())))
			c.report.record(r.Context(), http.StatusBadRequest, violations)
			return
		}
		// 记下处理函数实际的回答: 2xx = 改成拦截后会多拦一个现在能用的请求, 4xx = 本来就会被拒绝
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		c.report.record(r.Context(), recorder.status, violations)
	})
}

// verdictKey 校验结果从中间件的错误回调传回来用的 ctx 键。
type verdictKey struct{}

// violationsOf 校验一个请求。合契约、契约里没有这条路由、请求体没读完整, 都返回空。
//
// 校验库出意外 (panic) 时记 ERROR 并当作没有问题: 处理函数自己的检查仍在, 不能因为校验坏了把正常请求挡掉。
func (c *Checker) violationsOf(r *http.Request) (found []violation) {
	defer func() {
		if p := recover(); p != nil {
			// ⛔ 不写 panic 的内容: 它可能带着请求里的值
			c.logger.ErrorContext(r.Context(), "按契约校验请求时出错, 已照常处理",
				"event", "gateway.contract_check_failed", "path", r.URL.Path, "panic_type", fmt.Sprintf("%T", p))
			found = nil
		}
	}()
	release := func() {}
	defer func() { release() }()
	// 校验库会改它拿到的请求 (换掉请求体、改 ContentLength), 所以给它副本
	probe := r.WithContext(context.WithValue(r.Context(), verdictKey{}, &found))
	if r.Body != nil && r.Body != http.NoBody {
		body := &recordedBody{source: r.Body}
		// 读完才排队: 慢慢发的客户端不会占着名额
		body.onDone = func() {
			if body.read.Len() <= largeBody {
				return
			}
			select {
			case c.largeSlots <- struct{}{}:
				release = func() { <-c.largeSlots }
			case <-r.Context().Done(): // 请求已经超时或断开, 不等了
			}
		}
		probe.Body = body
		defer func() { r.Body = body.replay() }()
	}
	c.validate.forRequest(r).ServeHTTP(nil, probe)
	return found
}

// validator 校验用的两个 handler: 它们不写响应, 结果放进 ctx 里 verdictKey 指着的切片。
type validator struct {
	all   http.Handler // 列出全部不合的地方
	first http.Handler // 遇到第一处就停
}

// listAllMaxBody 请求体不超过这么多字节时列出全部不合的地方, 更大的只报第一处。
//
// 列全部时每个出错的数组元素都要建一个错误对象: 1 MiB 的请求体里塞几十万个坏元素, 一次要占几百 MB 内存。
// 正常的请求体只有几百字节。
const listAllMaxBody = 4 << 10

func (v *validator) forRequest(r *http.Request) http.Handler {
	if r.ContentLength >= 0 && r.ContentLength <= listAllMaxBody { // -1 = 长度未知 (chunked)
		return v.all
	}
	return v.first
}

// newValidator 解析契约并建好路由表。
func newValidator(contract []byte) (v *validator, err error) {
	doc, err := openapi3.NewLoader().LoadFromData(contract)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(context.Background()); err != nil {
		return nil, err
	}
	// 鉴权已在前面做完, 契约里的 security 在这里不判
	doc.Security = nil
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			op.Security = nil
		}
	}
	// 建路由表失败时这个库用 panic 报
	defer func() {
		if p := recover(); p != nil {
			v, err = nil, fmt.Errorf("按契约建路由表失败: %v", p)
		}
	}()
	return &validator{all: newValidationHandler(doc, true), first: newValidationHandler(doc, false)}, nil
}

func newValidationHandler(doc *openapi3.T, listAll bool) http.Handler {
	middleware := nethttpmiddleware.OapiRequestValidatorWithOptions(doc, &nethttpmiddleware.Options{
		Options: openapi3filter.Options{
			MultiError: listAll,
			// ⛔ 不代填默认值: 那会改请求 (处理函数自己有默认值)
			SkipSettingDefaults: true,
			SchemaValidationOptions: []openapi3.SchemaValidationOption{
				// 这个库默认不验 uuid
				openapi3.WithStringFormatValidator("uuid", openapi3.NewRegexpFormatValidator(openapi3.FormatOfStringForUUIDOfRFC9562)),
			},
		},
		DoNotValidateServers:  true, // servers 是给人看的地址清单, 不拿来核对 Host
		DiscardValidatedValue: true,
		ErrorHandlerWithOpts: func(ctx context.Context, err error, _ http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
			if opts.MatchedRoute == nil {
				return // 契约里没有的路径或方法: 交给后面的路由回 404 / 405
			}
			if found, ok := ctx.Value(verdictKey{}).(*[]violation); ok {
				*found = violationsIn(r.Method+" "+opts.MatchedRoute.Route.Path, err)
			}
		},
	})
	return middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
}
