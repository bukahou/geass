package verification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisStore 是 Store 的 Redis 实现, 生产期使用。
//
// 优势 (相对 MemoryStore):
//   - 跨服务实例共享 (k8s 多副本可用)
//   - 进程重启数据保留
//   - TTL 由 Redis 服务端自动过期
//
// 配置: cmd/user/main.go 按 GEASS_USER_VERIFICATION_STORE=redis + GEASS_USER_REDIS_URL 切换。
//
// Key 格式: <prefix><token>, e.g. "geass:verify:abc123..." (用 prefix 隔离命名空间避免冲突)。
type RedisStore struct {
	client *redis.Client
	prefix string
}

// NewRedisStore 用 Redis URL 构造 (redis://[:password@]host:port[/db])。
func NewRedisStore(redisURL, prefix string) (*RedisStore, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("解析 Redis URL 失败: %w", err)
	}
	client := redis.NewClient(opt)

	// 启动期 ping 一次, 早失败
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("Redis ping 失败: %w", err)
	}

	return &RedisStore{
		client: client,
		prefix: prefix,
	}, nil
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
