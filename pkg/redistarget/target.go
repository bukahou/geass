// Package redistarget 描述「一个可选的 Redis」: 三种形态 (不用 / 单实例 / Sentinel)
// 及其配置校验。缓存 (pkg/cache) 与吊销纪元存储 (pkg/revocationstore) 共用这一份,
// 于是「什么算没配置、什么算配置写错」全项目只有一个答案。
//
// # 可选依赖的统一处置
//
//	没配置 (kind 为空 / none / noop) → 不用 Redis
//	配置格式错 (未知 kind、URL 解析失败、Sentinel 缺 master 或地址) → 启动失败, 这不会自愈
//	配了但连不上 → 由各使用方带自动重连继续运行, 期间按没有 Redis 处理
package redistarget

import (
	"errors"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

// Kind 是 Redis 的部署形态。
type Kind string

const (
	// KindRedis 单实例, 用 URL 连接。
	KindRedis Kind = "redis"
	// KindSentinel Sentinel 高可用, 用 master name + sentinel 地址表连接。
	KindSentinel Kind = "redis-sentinel"
)

// disabledKinds 是表示「不用 Redis」的写法。none 与 noop 都是部署里在用的值。
var disabledKinds = map[string]bool{"": true, "none": true, "noop": true}

// Target 是一个可选 Redis 的完整配置, 由各服务的 env 字段拼成。
type Target struct {
	Kind          string
	URL           string
	MasterName    string
	SentinelAddrs []string
	DB            int
}

// Enabled 报告是否配置了 Redis。未配置时其余字段一律不看。
func (t Target) Enabled() bool { return !disabledKinds[strings.TrimSpace(t.Kind)] }

// Validate 只检查配置本身, 不连 Redis。返回 error 即配置写错, 调用方应拒绝启动。
func (t Target) Validate() error {
	if !t.Enabled() {
		return nil
	}
	switch Kind(strings.TrimSpace(t.Kind)) {
	case KindRedis:
		if _, err := redis.ParseURL(t.URL); err != nil {
			return fmt.Errorf("解析 Redis URL 失败: %w", err)
		}
		return nil
	case KindSentinel:
		if strings.TrimSpace(t.MasterName) == "" {
			return errors.New("Redis Sentinel 缺少 master name")
		}
		if len(t.Addrs()) == 0 {
			return errors.New("Redis Sentinel 缺少 sentinel 地址列表")
		}
		return nil
	default:
		return fmt.Errorf("不支持的 Redis 形态 %q (可选: none / redis / redis-sentinel)", t.Kind)
	}
}

// IsSentinel 报告是否为 Sentinel 形态。
func (t Target) IsSentinel() bool { return Kind(strings.TrimSpace(t.Kind)) == KindSentinel }

// Master 返回去掉首尾空白的 master name。
func (t Target) Master() string { return strings.TrimSpace(t.MasterName) }

// Addrs 返回清洗后的 sentinel 地址表。
//
// 地址来自 ConfigMap 的逗号分隔串, env 库只按逗号切、不清洗。三种常见人为写法
// 都会产出【畸形但非空】的地址: "a, b"→" b" / "a,,c"→"" / "a,"→""。
// go-redis 不会把它们当配置错误, 而是拿着畸形地址反复重试。
func (t Target) Addrs() []string {
	out := make([]string, 0, len(t.SentinelAddrs))
	for _, a := range t.SentinelAddrs {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}
