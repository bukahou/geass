package otel

import (
	"context"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// NewForwardingTransport 构造「原样转发浏览器请求」用的出站: 与 NewHTTPClient 同样带追踪、走明文 HTTP/2,
// 只是 span 上的地址不带查询串。
//
// 普通的服务间调用没有查询串 (参数在请求体里), 而转发来的地址有, 里面可能是授权码这类凭证;
// otelhttp 把整个地址写进 url.full, 没有开关可以关。做法是在它前后各夹一层: 前一层把查询串取下来放进 ctx,
// 后一层在真正发出之前放回去 —— 下游收到的一个字节都不少。
func NewForwardingTransport() http.RoundTripper {
	return queryHider{next: otelhttp.NewTransport(queryRestorer{next: newH2CTransport()})}
}

type hiddenQueryKey struct{}

// queryHider 把查询串从地址上取下来, 放进 ctx。
type queryHider struct{ next http.RoundTripper }

func (t queryHider) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.RawQuery == "" {
		return t.next.RoundTrip(r)
	}
	return t.next.RoundTrip(withRawQuery(context.WithValue(r.Context(), hiddenQueryKey{}, r.URL.RawQuery), r, ""))
}

// queryRestorer 把取下来的查询串放回地址上。
type queryRestorer struct{ next http.RoundTripper }

func (t queryRestorer) RoundTrip(r *http.Request) (*http.Response, error) {
	query, ok := r.Context().Value(hiddenQueryKey{}).(string)
	if !ok {
		return t.next.RoundTrip(r)
	}
	return t.next.RoundTrip(withRawQuery(r.Context(), r, query))
}

// withRawQuery 复制一份请求, 换掉 ctx 与查询串 (RoundTripper 不能改收到的那一个)。
func withRawQuery(ctx context.Context, r *http.Request, query string) *http.Request {
	out := r.WithContext(ctx)
	target := *r.URL
	target.RawQuery = query
	out.URL = &target
	return out
}
