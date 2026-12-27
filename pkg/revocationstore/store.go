// Package revocationstore 装配吊销纪元存储 (Redis), 是 user 与 gateway 两侧的唯一装配入口 ——
// user 写、gateway 读, 两侧必须选到同一个 Redis 与同一个键前缀, 所以只写一处。
//
// 键是 <前缀><用户编号> (只有前缀 = 全站纪元), 值是 Unix 秒的十进制串; 格式由身份内核的 redisstore 定。
// 留多久用它的缺省 (91 天): 内核按会话的最长寿命核对, 短了拒绝构造。
//
// # Redis 是可选的
//
//	没配置        → 返回 nil; 视为未启用, 只靠 access TTL 兜底
//	配置写错      → error, 调用方拒绝启动 (这不会自愈)
//	配了但连不上  → 照常返回存储, 服务照常启动, 客户端按需重连; 连上前每次读写都报错:
//	                读侧放行并发 session.revocation_check_unavailable 事件, 写侧由调用方留痕后继续
//
// 连不上期间, 改密、封禁、登出对已签发 access token 的「立即生效」退回为「最长一个 access TTL 后生效」——
// 与不配 Redis 时相同。会话本身的吊销不依赖 Redis, 不受影响。
package revocationstore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/redisstore"
	"github.com/redis/go-redis/v9"

	"github.com/bukahou/geass/pkg/redistarget"
)

// 每个已登录的请求都要读一次, 所以宁可快点失败 (读不到就放行), 也不排队等一个挂住的 Redis; 不重试。
const (
	dialTimeout  = 300 * time.Millisecond
	readTimeout  = 200 * time.Millisecond
	writeTimeout = 200 * time.Millisecond
	noRetries    = -1 // go-redis 的约定: -1 = 不重试
	dialAttempts = 1  // 默认连 5 次、每次间隔 100 毫秒: Redis 停着时每个请求都要白等

	// probeTimeout 启动时探一次连不连得上, 只为了留一条日志
	probeTimeout = time.Second
)

// OpenOptional 按目标装配吊销纪元存储; 没配置时返回 nil (没有类型的 nil, 可以直接与 nil 比)。
func OpenOptional(ctx context.Context, t redistarget.Target, prefix string) (localaccount.EpochStore, error) {
	if !t.Enabled() {
		return nil, nil
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	if prefix == "" { // 内核会换成它自己的缺省前缀: 以前写的纪元就全读不到了, 而且没有任何症状
		return nil, errors.New("吊销纪元的键前缀不能为空")
	}
	client, err := newClient(t)
	if err != nil {
		return nil, err
	}
	store, err := redisstore.NewStore(client, redisstore.WithEpochPrefix(prefix))
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("吊销纪元存储的配置不合法: %w", err)
	}
	probe(ctx, client, t.Kind)
	return store, nil
}

// newClient 建客户端; 不连接, 用到时才连, 断了自己重连。
func newClient(t redistarget.Target) (redis.UniversalClient, error) {
	if t.IsSentinel() {
		return redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName: t.Master(), SentinelAddrs: t.Addrs(), DB: t.DB,
			DialTimeout: dialTimeout, ReadTimeout: readTimeout, WriteTimeout: writeTimeout, MaxRetries: noRetries, DialerRetries: dialAttempts,
		}), nil
	}
	opt, err := redis.ParseURL(t.URL)
	if err != nil {
		return nil, fmt.Errorf("解析 Redis URL 失败: %w", err)
	}
	opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout, opt.MaxRetries, opt.DialerRetries = dialTimeout, readTimeout, writeTimeout, noRetries, dialAttempts
	return redis.NewClient(opt), nil
}

func probe(ctx context.Context, client redis.UniversalClient, kind string) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		slog.WarnContext(ctx, "吊销纪元存储暂时连不上 Redis, 照常启动; 连上前改密、封禁、登出对已签发的 access token 要等它过期才生效",
			"kind", kind, "err", err)
	}
}
