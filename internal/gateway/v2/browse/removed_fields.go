package browse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"connectrpc.com/connect"
)

// filterQueryRoutes 组合筛选的三个端点 (请求体都是 BrowseQueryInput) —— 写法同生成的路由表
// (api.HandlerWithOptions 注册时的「方法 + 空格 + 路径模板」, 即 http.Request.Pattern)。
// 表与路由表对不上时, 带旧字段的请求会被放行: 由 v2 包经完整路由栈逐个端点打一遍的测试守着。
var filterQueryRoutes = map[string]bool{
	http.MethodPost + " /api/v2/browse/{mediaType}/query":     true,
	http.MethodPost + " /api/v2/browse/anime/query":           true,
	http.MethodPost + " /api/v2/browse/uraanime/series-query": true,
}

// ErrRemovedQueryField 组合筛选的请求体带了已拿掉的字段 (包在 invalid_argument 里)。
var ErrRemovedQueryField = errors.New("请求体带了已停用的字段")

// removedQueryFields 已从组合筛选请求体里拿掉的字段 → 给调用方的说明。
var removedQueryFields = map[string]string{
	"facet": "facet (单个维度值) 已改为 facets (维度值列表), 请求体请用 facets: [{field, value}]",
}

// RejectRemovedQueryFields 组合筛选的请求体带了已拿掉的字段 → 400。
//
// 生成的严格处理器解码请求体时忽略不认识的字段: 只从契约里删掉 facet 的话, 旧写法会被当成「不按维度筛」
// 静默放行 (结果里多出一批不符合条件的作品, 没有任何报错) ⇒ 在解码之前看一眼请求体的顶层字段。
// 只管这三个端点、只认 removedQueryFields 里的字段; 别的不认识的字段照旧由生成代码处理。
// 请求体不是 JSON 对象、或读不完 (超过上限) 时原样交给后面, 由生成代码按原来的方式报错。
func RejectRemovedQueryFields(writeErr func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !filterQueryRoutes[r.Pattern] || r.Body == nil {
				next.ServeHTTP(w, r)
				return
			}
			body, readErr := io.ReadAll(r.Body)
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), errReader{readErr}))
			if readErr == nil {
				var top map[string]json.RawMessage
				if json.Unmarshal(body, &top) == nil {
					for name, hint := range removedQueryFields {
						if _, ok := top[name]; ok {
							writeErr(w, r, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%w: %s", ErrRemovedQueryField, hint)))
							return
						}
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// errReader 读完已读出的部分之后, 原样交出读请求体时遇到的错误 (nil 时即 EOF)。
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	return 0, io.EOF
}
