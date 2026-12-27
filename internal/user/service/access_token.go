package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/client"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// RevocationEpochs 吊销纪元的只读口: 一个人的纪元是 T, 就是「T 之前签发的访问令牌一律失效」。
type RevocationEpochs interface {
	LoadEpoch(ctx context.Context, key string) (epoch time.Time, found bool, err error)
}

// siteWideEpochKey 全站纪元 (登出所有人) 在存储里的键: 空串, 是身份内核公开的约定。
//
// ⛔ 按用户读写纪元之前都要先拒绝空编号: 漏填一个编号, 写进去就等于登出所有人。
const siteWideEpochKey = ""

// AccessTokens 签访问令牌 —— 本服务里只有这一处: 登录、续期、改密 / 改邮箱后给当前设备重签都经过它。
//
// ⭐ 难点在签发时刻。吊销按「签发时刻早于纪元」判, 而纪元会推到「现在这一秒的下一秒」; 刚吊销过之后签的令牌若写现在,
// 一出来就已经失效。所以签发时刻取这几个里最晚的: 现在往前放几秒 (容许几台机器的时钟差, 吊销才挡得住别的机器刚签的)、
// 这个人的纪元、全站纪元、调用方给的重签时刻。
type AccessTokens struct {
	auth   client.AuthClient
	epochs RevocationEpochs // nil = 没启用吊销纪元
	ttl    time.Duration
	now    func() time.Time
}

// NewAccessTokens 构造。epochs 为 nil = 没启用吊销纪元; ttl 必须大于 0 (默认值只在配置里)。
func NewAccessTokens(auth client.AuthClient, epochs RevocationEpochs, ttl time.Duration) (*AccessTokens, error) {
	if auth == nil {
		return nil, errors.New("签访问令牌缺少 auth 客户端")
	}
	if ttl <= 0 {
		return nil, errors.New("必须给出大于 0 的访问令牌有效期")
	}
	return &AccessTokens{auth: auth, epochs: epochs, ttl: ttl, now: time.Now}, nil
}

// SigningEpochs 签令牌之前读到的两个纪元; 零值 = 没有 (或没读到)。
//
// ⭐ 登录要按这个次序: 先读它 → 写会话 → 再读一次账号能不能用 → 签令牌。⛔ 它不能放到读账号之后: 读完账号恰好封禁的话,
// 令牌就按封禁推出来的新纪元签, 反而能一直用到过期。
type SigningEpochs struct{ user, siteWide time.Time }

// epochReadTimeout 读两个纪元一共最多等多久: 存储挂住时照常签, 不让登录跟着挂住。
const epochReadTimeout = 500 * time.Millisecond

// LoadEpochs 读这个人与全站的吊销纪元。读不到时照常往下走 (那一项当没有) 并记 WARN: 后果只是令牌可能一签出来就失效,
// 要再续期一次; ⛔ 不因此让人登录不了。
func (t *AccessTokens) LoadEpochs(ctx context.Context, userID binuuid.ID) SigningEpochs {
	var out SigningEpochs
	if t.epochs == nil {
		return out
	}
	readCtx, cancel := context.WithTimeout(ctx, epochReadTimeout)
	defer cancel()
	load := func(key string) time.Time {
		epoch, found, err := t.epochs.LoadEpoch(readCtx, key)
		if err != nil {
			slog.WarnContext(ctx, "读不到吊销纪元, 照常签发访问令牌",
				"event", string(audit.SessionRevocationCheckUnavailable), "user_id", userID.String(), "site_wide", key == siteWideEpochKey, "err", err)
			return time.Time{}
		}
		if !found {
			return time.Time{}
		}
		return epoch
	}
	if !userID.IsZero() {
		out.user = load(userID.String())
	}
	out.siteWide = load(siteWideEpochKey)
	return out
}

// Sign 给 user 的这条会话签一张访问令牌。
//
// epochs 是写会话之前读的 (LoadEpochs); reissueAt 是改密、改邮箱之后要求的重签时刻, 别处给零值 ——
// 它与纪元是同一刻, 但那一刻纪元读不到的话, 只靠「现在往前放几秒」签出来的当场失效。
func (t *AccessTokens) Sign(ctx context.Context, user *model.User, sessionID string, epochs SigningEpochs, reissueAt time.Time) (*client.SignResult, error) {
	issuedAt := t.now().Add(-localaccount.ClockSkewAllowance)
	for _, at := range []time.Time{epochs.user, epochs.siteWide, reissueAt} {
		if at.After(issuedAt) {
			issuedAt = at
		}
	}
	signed, err := t.signWithRetry(ctx, client.SignInput{Claims: AccessClaimsFor(user, sessionID), TTL: t.ttl, IssuedAt: issuedAt})
	if err != nil {
		return nil, fmt.Errorf("签发 access_token 失败: %w", err)
	}
	return signed, nil
}

// signRetryDelays 是签发失败后、下一次尝试前的等待 —— 共 len+1 次尝试。
//
// ⭐ 为什么值得重试: auth 有 2 个以上副本, 典型的失败是滚动发布 / 驱逐时连到了正在退出的那个 Pod
// (connection refused, 立即失败), 下一次大概率落到健康的副本上。
// ⚠️ 每次尝试另有 signAttemptTimeout 封顶 —— 不封的话会继承 client 的 10s 超时,
// 一个挂住的 auth 会让请求等上半分钟。
var signRetryDelays = []time.Duration{100 * time.Millisecond, 300 * time.Millisecond}

const signAttemptTimeout = 1500 * time.Millisecond

// signWithRetry 签发 access token, 对短暂故障做有界重试 (最坏约 5 秒)。调用方取消则立即停止。
func (t *AccessTokens) signWithRetry(ctx context.Context, in client.SignInput) (*client.SignResult, error) {
	for attempt := 0; ; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, signAttemptTimeout)
		res, err := t.auth.Sign(attemptCtx, in)
		cancel()
		if err == nil {
			return res, nil
		}
		if attempt >= len(signRetryDelays) || ctx.Err() != nil {
			return nil, err
		}
		slog.WarnContext(ctx, "签发 access_token 失败, 重试", "attempt", attempt+1, "err", err)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(signRetryDelays[attempt]):
		}
	}
}
