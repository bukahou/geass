package shared

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
)

// ⭐ 一块内容都没有时: 有块取失败 → 返回那次失败; 只是「没有」(NotFound) 或都查成了 → 照旧答空。
// 有内容时永远不报错 (缺的那块省略)。
func Test取失败的块_只在一无所有时才算失败(t *testing.T) {
	ctx := context.Background()
	down := connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
	missing := connect.NewError(connect.CodeNotFound, errors.New("作品 未找到"))
	for _, c := range []struct {
		name  string
		errs  []error
		items int
		want  error
	}{
		{"都查成了", nil, 0, nil},
		{"只有 NotFound", []error{missing}, 0, nil},
		{"有一块取失败", []error{missing, down}, 0, down},
		{"有一块取失败, 但有内容", []error{down}, 1, nil},
	} {
		var f Failures
		for _, err := range c.errs {
			f.Add(ctx, "test", err)
		}
		if got := f.ErrIfEmpty(c.items); !errors.Is(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: 应为 %v, 实际 %v", c.name, c.want, got)
		}
	}
}
