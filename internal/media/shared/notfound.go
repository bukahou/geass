package shared

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"gorm.io/gorm"
)

// LookupRPCError 取【一部】作品 (按编号 / 番号 / 集号) 的 RPC 的错误映射:
// 没有这一部 → NotFound「<what> 未找到」, 其余 (库连不上、超时……) 交给 internal。
//
// 约定: 仓储取一行时, 没有就原样透出 gorm.ErrRecordNotFound, 服务层照传, 只在这里翻成 NotFound ——
// ⛔ 不用 (nil, nil) 表示「没有」: 漏判一次就是空指针, 或者把「没有」当成查成了继续往下走。
func LookupRPCError(ctx context.Context, err error, what string, internal func(context.Context, error) error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return connect.NewError(connect.CodeNotFound, errors.New(what+" 未找到"))
	}
	return internal(ctx, err)
}
