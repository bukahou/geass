package identitykernel

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/service"
)

// ownMailHourlyLimit 找回、登录着的人改密码, 这两份每小时各寄多少封。
//
// 不是配置: 它不随部署环境变 —— 只寄给账号上验证过的邮箱, 不会退信, 每个邮箱每天另有上限; 收得紧反而让人不登录就能把它用满。
const ownMailHourlyLimit = 1000

// mailQuota 发信的计数存储: 全站合计分成三份, 互不相干。
//
//   - 注册与换邮箱: 收信的地址是人随便填的, 寄出去可能退回来 —— 全站上限主要防的就是这一份, 上限可配 (openLimit);
//   - 找回密码: 只寄给账号上验证过的邮箱。但不登录就能申请, 而且不管那个地址有没有账号, 申请一次就计一次;
//   - 登录着的人改密码: 同样只寄给他自己验证过的邮箱。
//
// 内核只有一份合计, 不分开的话, 有人不登录就能把它用满, 忘了密码的、要改密码的人这一小时也收不到信 (登录过的设备同样要看这一份)。
type mailQuota struct {
	localaccount.CounterStore
	// openLimit 注册与换邮箱那一份每小时多少封
	openLimit int
}

func (q mailQuota) limitOf(share service.MailShare) int {
	switch share {
	case service.RecoveryMail, service.PasswordChangeMail:
		return ownMailHourlyLimit
	default:
		return q.openLimit
	}
}

// kernelLimit 交给内核的那一个上限: 几份里最大的。
func (q mailQuota) kernelLimit() int { return max(q.openLimit, ownMailHourlyLimit) }

// reported 报给内核的次数。内核拿它只与 kernelLimit 比大小, 上限小的那一份就垫高差的那么多, 正好在自己的上限处被拦下。
// 一次都没计过的不垫。存着的数不变。
func (q mailQuota) reported(ctx context.Context, dim localaccount.CounterDimension, state localaccount.CounterState) localaccount.CounterState {
	if dim == localaccount.CounterSendGlobal && state.Count > 0 {
		state.Count += q.kernelLimit() - q.limitOf(service.MailShareFrom(ctx))
	}
	return state
}

func (q mailQuota) keyOf(ctx context.Context, dim localaccount.CounterDimension, key string) string {
	if share := service.MailShareFrom(ctx); dim == localaccount.CounterSendGlobal && share != service.SharedMail {
		return string(share) + ":" + key
	}
	return key
}

func (q mailQuota) PeekCounter(ctx context.Context, dim localaccount.CounterDimension, key string) (localaccount.CounterState, error) {
	state, err := q.CounterStore.PeekCounter(ctx, dim, q.keyOf(ctx, dim, key))
	return q.reported(ctx, dim, state), err
}

func (q mailQuota) BumpCounter(ctx context.Context, dim localaccount.CounterDimension, key string, now time.Time, decay localaccount.CounterDecay) (localaccount.CounterState, error) {
	state, err := q.CounterStore.BumpCounter(ctx, dim, q.keyOf(ctx, dim, key), now, decay)
	return q.reported(ctx, dim, state), err
}

func (q mailQuota) ResetCounter(ctx context.Context, dim localaccount.CounterDimension, key string) error {
	return q.CounterStore.ResetCounter(ctx, dim, q.keyOf(ctx, dim, key))
}
