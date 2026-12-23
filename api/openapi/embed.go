// Package openapi 把对外契约编进程序, 供网关在运行时按契约校验请求。
package openapi

import _ "embed"

// GatewayV2 是 v2 契约原文 (YAML)。go:embed 只能取本目录及以下的文件, 所以这个包放在契约旁边。
//
//go:embed gateway-v2.yaml
var GatewayV2 []byte
