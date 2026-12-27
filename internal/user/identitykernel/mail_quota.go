package identitykernel

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/service"
)

// mailQuota 发信的计数存储: 全站合计分成两份, 上限相同、互不相干。
//
//   - 注册与换邮箱: 收信的地址是人随便填的, 寄出去可能退回来 —— 全站上限主要防的就是这一份;
//   - 找回密码: 只寄给账号上验证过的邮箱。但不管那个地址有没有账号, 申请一次就计一次。
//
// 内核只有一份合计, 不分开的话, 有人拿注册把它用满, 忘了密码的人这一小时也收不到信 (登录过的设备同样要看这一份)。
type mailQuota struct{ localaccount.CounterStore }

// recoveryKeyPrefix 找回那一份的键: 在内核的键前面加上它。
const recoveryKeyPrefix = "recovery:"

func (q mailQuota) keyOf(ctx context.Context, dim localaccount.CounterDimension, key string) string {
	if dim == localaccount.CounterSendGlobal && service.IsRecoveryMail(ctx) {
		return recoveryKeyPrefix + key
	}
	return key
}

func (q mailQuota) PeekCounter(ctx context.Context, dim localaccount.CounterDimension, key string) (localaccount.CounterState, error) {
	return q.CounterStore.PeekCounter(ctx, dim, q.keyOf(ctx, dim, key))
}

func (q mailQuota) BumpCounter(ctx context.Context, dim localaccount.CounterDimension, key string, now time.Time, decay localaccount.CounterDecay) (localaccount.CounterState, error) {
	return q.CounterStore.BumpCounter(ctx, dim, q.keyOf(ctx, dim, key), now, decay)
}

func (q mailQuota) ResetCounter(ctx context.Context, dim localaccount.CounterDimension, key string) error {
	return q.CounterStore.ResetCounter(ctx, dim, q.keyOf(ctx, dim, key))
}
