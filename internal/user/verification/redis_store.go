package verification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrUnavailable 表示【连接不上 Redis】, 区别于【配置写错了】。
//
// 两者处置相反, 必须分开:
//   - 配置错误 (URL 解析失败 / master name 为空 / 地址列表为空): 部署事故, 不会自愈
//     → 启动即炸
//   - 连接失败 (Redis 挂了 / 网络不通): 外部依赖故障, 会恢复
//     → 降级为内存实现继续启动
//
// 为什么不能一律 os.Exit: user 服务只有【注册两步 / 忘记密码 / 邮箱验证】这 6 个方法
// 碰验证码存储, 而【登录 / 令牌续期 / profile / 会话管理】全都不碰 (已逐方法实测)。
// 若 Redis 挂着时恰好有 Pod 重启 (节点排空 / 滚动更新 / OOM), 硬依赖会让该 Pod 起不来,
// 两个副本都轮到就是【登录全站不可用】—— 为了保护低频的注册, 把高频刚需的登录赔进去,
// 代价不成比例。
var ErrUnavailable = errors.New("Redis 不可用")

// RedisStore 是 Store 的 Redis 实现, 生产期使用。
//
// 优势 (相对 MemoryStore):
//   - 跨服务实例共享 (k8s 多副本可用)
//   - 进程重启数据保留
//   - TTL 由 Redis 服务端自动过期
//
// 配置: cmd/user/main.go 按 GEASS_USER_VERIFICATION_STORE 选实现
// (redis = 单实例 / redis-sentinel = 高可用)。
//
// Key 格式: <prefix><token>, e.g. "geass:verify:abc123..." (用 prefix 隔离命名空间避免冲突)。
type RedisStore struct {
	client *redis.Client
	prefix string
}

// NewRedisStore 用 Redis URL 构造单实例 client (redis://[:password@]host:port[/db])。
//
// ⚠️ 单实例无故障转移: Redis 挂了验证码功能即不可用。生产用 NewRedisSentinelStore。
func NewRedisStore(redisURL, prefix string) (*RedisStore, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("解析 Redis URL 失败: %w", err)
	}
	return newPingedRedisStore(redis.NewClient(opt), prefix)
}

// NewRedisSentinelStore 用 Sentinel 构造高可用 client (生产用)。
//
// 与单实例版共用全部读写方法 —— go-redis 的 NewFailoverClient 返回的同样是
// *redis.Client, 故 RedisStore 的字段与 Set/Get/Delete 一个字都不用改。
// client 会持续向 sentinel 询问当前 master, master 切换后自动跟随, 调用方无感。
//
// masterName 必须与 sentinel 配置里 `sentinel monitor <name>` 的名字一致;
// sentinelAddrs 应给出全部 sentinel —— 只给一个等于把它变成新的单点。
func NewRedisSentinelStore(masterName string, sentinelAddrs []string, db int, prefix string) (*RedisStore, error) {
	masterName = strings.TrimSpace(masterName)
	if masterName == "" {
		return nil, errors.New("Redis Sentinel 缺少 master name")
	}
	addrs := sanitizeAddrs(sentinelAddrs)
	if len(addrs) == 0 {
		return nil, errors.New("Redis Sentinel 缺少 sentinel 地址列表")
	}
	return newPingedRedisStore(redis.NewFailoverClient(&redis.FailoverOptions{
		MasterName:    masterName,
		SentinelAddrs: addrs,
		DB:            db,
	}), prefix)
}

// newPingedRedisStore 是两个构造函数的共同尾巴: 启动期 ping 一次早失败。
//
// 配错地址时宁可启动即炸, 也不要"跑起来了但每次验证码都查不到" —— 后者会表现为
// 用户注册随机失败, 比启动失败难查得多。
func newPingedRedisStore(client *redis.Client, prefix string) (*RedisStore, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		// 关掉再返回, 否则漏一个后台连接协程。
		// 这里与 pkg/cache 的处理【刻意不同】: 缓存连不上仍可返回自身(运行期对故障免疫,
		// 且能自动重连); 而验证码存储连不上就是不能用 —— Set/Get 全部报错等于注册 100% 失败,
		// 不如让 main 降级到内存实现, 那样注册至少还有约 50% 成功率(撞对副本就成)。
		_ = client.Close()
		return nil, fmt.Errorf("%w: ping 失败: %v", ErrUnavailable, err)
	}
	return &RedisStore{client: client, prefix: prefix}, nil
}

func (s *RedisStore) Set(ctx context.Context, token string, data Data, ttl time.Duration) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化 verification data 失败: %w", err)
	}
	return s.client.Set(ctx, s.key(token), payload, ttl).Err()
}

func (s *RedisStore) Get(ctx context.Context, token string) (*Data, error) {
	raw, err := s.client.Get(ctx, s.key(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var data Data
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("反序列化 verification data 失败: %w", err)
	}
	return &data, nil
}

func (s *RedisStore) Delete(ctx context.Context, token string) error {
	return s.client.Del(ctx, s.key(token)).Err()
}

// Close 关闭 Redis 连接。
func (s *RedisStore) Close() error {
	return s.client.Close()
}

func (s *RedisStore) key(token string) string {
	return s.prefix + token
}

// sanitizeAddrs 去掉地址表里的空白与空项。
//
// 为什么需要: 地址来自 ConfigMap 的逗号分隔串, 而 env 库只按逗号切、不做清洗。
// 实测三种常见人为写法都会产出【畸形但非空】的地址:
//
//	"a:26379, b:26379"   → [" b:26379"]  前导空格
//	"a:26379,,c:26379"   → [""]          中间多写一个逗号
//	"a:26379,"           → [""]          尾随逗号
//
// 这些都不会被 go-redis 当作配置错误 —— 它会拿着畸形地址反复重试, 表现为
// 验证码时有时无, 也就是【用户注册随机失败】。引入 Sentinel 本就是为了消灭
// 这个症状, 不该在接线处又造一个同样的坑。
func sanitizeAddrs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, a := range in {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}
