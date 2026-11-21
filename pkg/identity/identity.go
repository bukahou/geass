// Package identity 定义网关与下游服务之间传递「调用者是谁」的元数据: 头名与解析。
//
// 网关验签后把调用者注入这些头, 下游服务信任它们 (集群内可达, 网关会剥离客户端伪造的同名头)。
// ⭐ 头名只在这里定义; 各处引用这里的常量, ⛔ 不各写一份字面量。
package identity

import (
	"errors"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/bukahou/geass/pkg/binuuid"
)

const (
	// HeaderUserID 调用者的用户 id (UUID 字符串形式)。HTTP 头名不区分大小写。
	HeaderUserID = "X-User-Id"
	// HeaderSessionID 调用者当前会话 id (来自 access token), 改密 / 改邮箱后重签当前设备时用。
	HeaderSessionID = "X-Session-Id"
)

// UserIDFromHeader 解析请求头里的调用者 id。缺失、不是合法 UUID、零值一律 unauthenticated。
//
// ⚠️ 值是 UUID 的字符串形式 —— 存储层的 BINARY(16) 不外泄到服务间契约。
// ⛔ 零值 UUID 不属于任何人: 放行它会让数据归到同一个「无人」账下。
func UserIDFromHeader(h http.Header) (binuuid.ID, error) {
	raw := h.Get(HeaderUserID)
	if raw == "" {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New("缺少 "+HeaderUserID+" header (gateway 应注入)"))
	}
	id, err := binuuid.Parse(raw)
	if err != nil {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			fmt.Errorf("%s 不是合法 UUID: %s", HeaderUserID, raw))
	}
	if id.IsZero() {
		return binuuid.Nil, connect.NewError(connect.CodeUnauthenticated,
			errors.New(HeaderUserID+" 是零值 UUID"))
	}
	return id, nil
}
