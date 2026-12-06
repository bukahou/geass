package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/bukahou/gokit/localauth"
)

// 续期失败只有「令牌本身的问题」回 401 (ErrInvalidRefreshToken): 令牌无效 / 过期 / 被判定重复使用 /
// 账号状态不允许续期 —— localauth 对这几类统一给 CodeInvalidCredentials。
// 其它错误 (生成新令牌的随机数失败、存储故障、将来新增的任何错误) 一律是内部错误:
// 客户端收到 401 会清掉登录, 把内部故障报成 401 等于把人误登出。
func Test续期失败_只有令牌问题才回401(t *testing.T) {
	tokenProblem := localauth.NewError(localauth.CodeInvalidCredentials, "凭据无效")
	if err := refreshFailure(tokenProblem); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("令牌问题应映射成 ErrInvalidRefreshToken, 实际 %v", err)
	}
	if err := refreshFailure(fmt.Errorf("包了一层: %w", tokenProblem)); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("被包装的令牌问题也应识别, 实际 %v", err)
	}

	for name, cause := range map[string]error{
		"生成新令牌失败": fmt.Errorf("生成 refresh token 失败: %w", errors.New("entropy source unavailable")),
		"存储故障":    localauth.NewError(localauth.CodeLookupUnavailable, "轮换会话失败"),
		"未知的模块错误": localauth.NewError(localauth.CodeMisconfigured, "配置缺失"),
	} {
		err := refreshFailure(cause)
		if errors.Is(err, ErrInvalidRefreshToken) {
			t.Errorf("%s: 非令牌问题不该映射成 401, 实际 %v", name, err)
		}
		if !errors.Is(err, cause) {
			t.Errorf("%s: 内部错误应保留原因链, 实际 %v", name, err)
		}
	}
}

// 对照 (走真实的 localauth 轮换): 乱填的令牌与用过一次的旧令牌照旧是 ErrInvalidRefreshToken。
func Test续期失败_乱填与重复使用照旧401(t *testing.T) {
	svc, _, refresh, _ := newRefreshFixture(t, &flakyAuth{})
	ctx := context.Background()
	if _, err := svc.Refresh(ctx, "garbage-token", ""); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("乱填的令牌应 401, 实际 %v", err)
	}
	if _, err := svc.Refresh(ctx, refresh, ""); err != nil {
		t.Fatalf("首次续期应成功: %v", err)
	}
	if _, err := svc.Refresh(ctx, refresh, ""); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("重复使用的旧令牌应 401, 实际 %v", err)
	}
}
