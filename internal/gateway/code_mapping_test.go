package gateway

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"
)

// TestMapConnectCodeCanceled 钉住「调用方走了 ≠ 服务端故障」。
//
// 生产 2026-10-19: 一次跳页, 网关对每个在途请求都记了
// "BFF 下游调用失败 code=internal err=canceled: context canceled" —— 下游 client 已经
// 报对了 canceled, 是这张映射表没有这一项, 落进 default 的 500。
func TestMapConnectCodeCanceled(t *testing.T) {
	// 与生产同形: connect client 在 ctx 取消时给出的错误
	err := connect.NewError(connect.CodeCanceled, context.Canceled)

	status, code := mapConnectCode(connect.CodeOf(err))
	if status != 499 || code != "canceled" {
		t.Fatalf("canceled 映射成 %d/%s, 期望 499/canceled", status, code)
	}
	// respErr 只对 ≥500 记 ERROR 并附 traceId —— 取消必须落在这条线以下
	if status >= http.StatusInternalServerError {
		t.Fatal("取消被当成服务端故障")
	}
}

// TestMapConnectCodeKeepsFailures 阴性对照: 真正的故障仍是 5xx, 不被新分支吞掉。
func TestMapConnectCodeKeepsFailures(t *testing.T) {
	for code, want := range map[connect.Code]int{
		connect.CodeInternal:         http.StatusInternalServerError,
		connect.CodeUnknown:          http.StatusInternalServerError,
		connect.CodeUnavailable:      http.StatusServiceUnavailable,
		connect.CodeDeadlineExceeded: http.StatusGatewayTimeout,
	} {
		if got, _ := mapConnectCode(code); got != want {
			t.Errorf("%v → %d, 期望 %d", code, got, want)
		}
	}
}
