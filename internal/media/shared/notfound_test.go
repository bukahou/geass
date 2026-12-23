package shared

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"gorm.io/gorm"
)

// ⭐ 只有「没有这一行」是 NotFound; 库连不上、超时都交给 internal, ⛔ 不变成「未找到」。
func Test取一部作品的错误映射(t *testing.T) {
	internal := func(_ context.Context, err error) error { return connect.NewError(connect.CodeInternal, err) }
	for _, c := range []struct {
		err  error
		code connect.Code
		msg  string
	}{
		{gorm.ErrRecordNotFound, connect.CodeNotFound, "电影 未找到"},
		{fmt.Errorf("外面包了一层: %w", gorm.ErrRecordNotFound), connect.CodeNotFound, "电影 未找到"},
		{errors.New("invalid connection"), connect.CodeInternal, "invalid connection"},
		{context.DeadlineExceeded, connect.CodeInternal, context.DeadlineExceeded.Error()},
	} {
		var ce *connect.Error
		if err := LookupRPCError(context.Background(), c.err, "电影", internal); !errors.As(err, &ce) || ce.Code() != c.code || ce.Message() != c.msg {
			t.Errorf("%v: 应为 %v「%s」, 实际 %v", c.err, c.code, c.msg, err)
		}
	}
}
