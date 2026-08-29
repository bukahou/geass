package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

// 配置错误必须 fail-fast: 返回 nil cache + 非 ErrUnavailable 的错误。
// 这类错误永远不会自愈, 静默降级只会让人以为缓存在工作。
func TestConfigErrorsAreNotUnavailable(t *testing.T) {
	cases := []struct {
		name string
		call func() (Cache, error)
	}{
		{"URL 解析失败", func() (Cache, error) { return NewRedisCache("://不是个URL") }},
		{"master name 为空", func() (Cache, error) {
			return NewRedisSentinelCache("", []string{"h:26379"}, 0)
		}},
		{"sentinel 地址表为空", func() (Cache, error) {
			return NewRedisSentinelCache("m", nil, 0)
		}},
		{"sentinel 地址全为空白", func() (Cache, error) {
			return NewRedisSentinelCache("m", []string{"", "  "}, 0)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := tc.call()
			if err == nil {
				t.Fatal("配置错误却构造成功了")
			}
			if errors.Is(err, ErrUnavailable) {
				t.Errorf("配置错误不该被归为 ErrUnavailable —— 那会让 main 降级启动, "+
					"而错配置永远不会自愈: %v", err)
			}
			if c != nil {
				t.Errorf("配置错误时应返回 nil cache, 实际 %v", c)
			}
		})
	}
}

// 连接失败必须【返回可用的 cache 对象 + ErrUnavailable】。
//
// 这是降级启动的关键契约: main 收到 ErrUnavailable 后会继续用这个 cache 跑下去。
// 若这里返回 nil, 服务会在第一次查询时 panic —— 一个为了提高可用性的改动
// 反而制造了必然崩溃, 所以必须锁死。
func TestUnavailableStillReturnsUsableCache(t *testing.T) {
	// 127.0.0.1:1 是特权端口, 正常机器上无人监听 → 连接立即被拒
	c, err := NewRedisCache("redis://127.0.0.1:1/0")

	if err == nil {
		t.Skip("127.0.0.1:1 意外可连, 跳过")
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("连接失败应归为 ErrUnavailable (main 据此决定降级), 实际: %v", err)
	}
	if c == nil {
		t.Fatal("连接失败时【必须】返回非 nil cache —— main 会继续用它, 返回 nil 将导致 panic")
	}

	// 且这个 cache 必须能安全使用: 读恒未命中, 写静默失败, 都不 panic
	ctx := context.Background()
	if _, hit := c.Get(ctx, "k"); hit {
		t.Error("连不上时不该报告命中")
	}
	c.Set(ctx, "k", []byte("v"), time.Minute) // 不 panic 即可
	_ = c.Close()
}

// 空前缀会匹配全库, 必须拒绝 —— 清缓存是低风险操作,
// 但"清光所有 key"不该由一个笔误触发。
func TestDeleteByPrefixRejectsEmpty(t *testing.T) {
	c, _ := NewRedisCache("redis://127.0.0.1:1/0")
	if c == nil {
		t.Skip("构造失败")
	}
	if _, err := c.DeleteByPrefix(context.Background(), "  "); err == nil {
		t.Error("空前缀应被拒绝")
	}
}
