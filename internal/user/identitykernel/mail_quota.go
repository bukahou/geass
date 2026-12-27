package identitykernel

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/service"
)

// mailQuota 发信的计数存储: 全站合计分成三份, 上限相同、互不相干。
//
//   - 注册与换邮箱: 收信的地址是人随便填的, 寄出去可能退回来 —— 全站上限主要防的就是这一份;
//   - 找回密码: 只寄给账号上验证过的邮箱。但不登录就能申请, 而且不管那个地址有没有账号, 申请一次就计一次;
//   - 登录着的人改密码: 同样只寄给他自己验证过的邮箱。
//
// 内核只有一份合计, 不分开的话, 有人不登录就能把它用满, 忘了密码的、要改密码的人这一小时也收不到信 (登录过的设备同样要看这一份)。
type mailQuota struct{ localaccount.CounterStore }

func (q mailQuota) keyOf(ctx context.Context, dim localaccount.CounterDimension, key string) string {
	if share := service.MailShareFrom(ctx); dim == localaccount.CounterSendGlobal && share != service.SharedMail {
		return string(share) + ":" + key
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
