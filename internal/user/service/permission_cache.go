package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/bukahou/geass-v3/pkg/binuuid"
)

// 权限缓存。
//
// # ⚠️ 缓存本身与「改权限即时生效」是对立的，所以形态必须受限
//
// §22.4 决定④把权限【排除出 JWT】，理由是：权限进 token 就必然要求
// 「权限变更时吊销全部会话」，否则撤权要等 token 过期才生效。
// 不放进去，那整条要求就不存在。
//
// ⚠️ 但缓存的本质就是让改动不立即生效 —— 它只是把窗口从 token TTL
// 缩短到 cache TTL。若只是「加个 TTL 缓存」，决定④的理由就被削弱了。
//
// 所以这里的缓存必须满足一个额外条件：**失效是确定性的，不是等 TTL 过期**。
// 授予/撤销时显式删 key，全部 Pod 下一次读就看到新值。
//
// # ⛔ 不得加进程内缓存（这条是硬约束，不是偏好）
//
// 进程内那一层必须靠 pub/sub 之类的机制失效，而【漏一条消息 = 该 Pod
// 永久持有已撤销的权限】。它省下的是一次内网 Redis 往返（~1ms），
// 换来的是一个无症状的越权窗口 —— 那正是决定④要根除的失效形状，
// 只是换了个位置。
//
// ⚠️ 谁要加，必须先回答：漏掉一次失效之后，靠什么发现？
const (
	permCacheKeyPrefix = "geass:perm:"

	// permCacheTTL 是兜底而非主要失效手段。
	//
	// ⚠️ 它存在的意义是「万一某次 DEL 没成功」——
	// ⛔ 不要把它调长到几小时然后指望 DEL：那等于把正确性押在一次
	// 网络操作上，而缓存失效是出了名的会失败的操作。
	permCacheTTL = 5 * time.Minute
)

func permCacheKey(userID binuuid.ID) string {
	return permCacheKeyPrefix + userID.String()
}

// cachedPermissions 读权限，优先走缓存。
//
// ⚠️ 缓存不可用时【回源而不是报错】—— pkg/cache 的契约就是「任何内部错误
// 自行吞掉并降级」。缓存挂了应该变慢，不该变成不可用。
func (s *userService) cachedPermissions(ctx context.Context, userID binuuid.ID) ([]string, error) {
	if s.cache == nil {
		return s.permRepo.ListByUserID(ctx, userID)
	}

	key := permCacheKey(userID)
	if raw, hit := s.cache.Get(ctx, key); hit {
		var perms []string
		if err := json.Unmarshal(raw, &perms); err == nil {
			// ⭐ 空数组是【合法的缓存值】—— 普通用户就是没有权限。
			// ⛔ 不得把「缓存里是空数组」当成未命中而回源，
			// 那会让最常见的那类用户（权限为空）永远打不中缓存。
			return perms, nil
		}
		// 反序列化失败 = 缓存里是脏数据。记一笔并回源，⛔ 不要静默忽略：
		// 它意味着写入方与读取方对格式的理解不一致。
		slog.WarnContext(ctx, "权限缓存反序列化失败, 已回源", "user_id", userID.String())
	}

	perms, err := s.permRepo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if b, err := json.Marshal(perms); err == nil {
		s.cache.Set(ctx, key, b, permCacheTTL)
	}
	return perms, nil
}

// invalidatePermissions 在授予/撤销后【确定性地】失效缓存。
//
// ⚠️ 失败必须留下 WARN —— 那意味着一次权限变更可能要等 TTL 才生效，
// 而「撤销的权限还生效着」是一个安全事件，不是一次可以忽略的缓存抖动。
// ⛔ 不要把这个错误吞掉。
func (s *userService) invalidatePermissions(ctx context.Context, userID binuuid.ID) {
	if s.cache == nil {
		return
	}
	// DeleteByPrefix 用完整 key 作前缀 —— 精确匹配一个 key。
	if _, err := s.cache.DeleteByPrefix(ctx, permCacheKey(userID)); err != nil {
		slog.WarnContext(ctx, "权限缓存失效失败, 变更可能要等 TTL 才生效",
			"err", err, "user_id", userID.String(), "ttl", permCacheTTL)
	}
}

// 编译期确认 cache 字段类型 —— 换实现时这行会提示。
