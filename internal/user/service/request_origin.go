package service

import (
	"context"

	"github.com/bukahou/geass/pkg/clientsource"
)

// RequestOrigin 一次请求从哪里来。API 层放进 ctx: 身份内核按 ctx 取来源与语言, 建会话与登录记录从这里取设备。
type RequestOrigin struct {
	// Address 网关解析好的来源地址 (完整地址, 登录记录与设备列表显示它); 空串 = 认不出
	Address string
	// UserAgent 浏览器 / App 的 User-Agent, 只用来给设备起名; DeviceInfo 没有它时用的说明
	UserAgent, DeviceInfo string
	// AcceptLanguage 浏览器的语言偏好 (原样的请求头), 信按它选语言
	AcceptLanguage string
}

type requestOriginKey struct{}

// WithRequestOrigin 把请求的来历放进 ctx。
func WithRequestOrigin(ctx context.Context, o RequestOrigin) context.Context {
	return context.WithValue(ctx, requestOriginKey{}, o)
}

// RequestOriginFrom 取出请求的来历; 没放过是零值。
func RequestOriginFrom(ctx context.Context) RequestOrigin {
	o, _ := ctx.Value(requestOriginKey{}).(RequestOrigin)
	return o
}

// SourceKey 计数与限量用的来源 (IPv6 按 /64); 空串 = 认不出, 不按来源计。
func (o RequestOrigin) SourceKey() string { return clientsource.KeyOf(o.Address) }

// deviceName 设备列表与登录记录里的名字; 认不出是空串。
func (o RequestOrigin) deviceName() string { return sessionDeviceInfo(o.UserAgent, o.DeviceInfo) }
