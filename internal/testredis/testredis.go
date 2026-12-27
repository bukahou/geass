// Package testredis 是要真 Redis 的测试的唯一入口 (只给 _test.go 用)。
//
//	GEASS_TEST_REDIS_URL       测试用的 Redis; 没设时跳过
//	GEASS_TEST_REDIS_REQUIRED  设为 1 时 (CI), 没设地址直接失败 —— ⛔ 不让这些测试在流水线里静默跳过
package testredis

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	urlEnv      = "GEASS_TEST_REDIS_URL"
	requiredEnv = "GEASS_TEST_REDIS_REQUIRED"
)

// Open 返回测试 Redis 的地址、一个连好的客户端, 与只属于这个测试的键前缀 (以冒号结尾, 结束时整段清掉)。
func Open(t testing.TB) (url string, client *redis.Client, prefix string) {
	t.Helper()
	url = os.Getenv(urlEnv)
	if url == "" {
		if os.Getenv(requiredEnv) == "1" {
			t.Fatalf("%s=1 但没设 %s: 这些测试不能在这里跳过", requiredEnv, urlEnv)
		}
		t.Skipf("未设置 %s, 跳过要 Redis 的测试", urlEnv)
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatalf("%s 不合法: %v", urlEnv, err)
	}
	client = redis.NewClient(opt)
	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatalf("连接测试 Redis 失败: %v", err)
	}
	prefix = fmt.Sprintf("geass-test:%d:", time.Now().UnixNano())
	t.Cleanup(func() {
		keys, _ := client.Keys(ctx, prefix+"*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
		_ = client.Close()
	})
	return url, client, prefix
}
