package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/permission"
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
//
// # ⭐ 失效用「代次号」而不是只删 key（撤权竞态）
//
// 只删 key 有一个窗口: 读者未命中 → 读库拿到旧权限 → 撤权 (改库 + 删 key) → 读者把旧权限写回。
// 写回的旧值会一直被命中到 TTL 过期 —— 撤掉的权限最长 5 分钟仍有效。
//
// 所以每个用户有一个代次号 (permGenKeyPrefix, Redis INCR), 数据 key 带上代次:
//   - 读: 先读代次 g, 再读库, 写回 geass:perm:<uid>:<g>
//   - 撤 / 授: 改库之后 INCR 代次 (再顺手删掉旧代次的数据)
//
// 读者在撤权之前读的库, 就一定在 INCR 之前读的代次 ⇒ 它写回的是旧代次的 key, 之后没人再读它。
// (业界同一个做法的其它名字: generation key / versioned cache key。)
//
// ⚠️ 代次号本身不设过期: 一个用户一个整数, 量级是用户数。被淘汰掉 (Redis 内存满) 时退回代次 0,
// 最坏是窗口内一次竞态写回的旧值再被读到 —— 与改造前的失效形状相同, 不会更差。
const (
	permCacheKeyPrefix = "geass:perm:"
	permGenKeyPrefix   = "geass:permgen:"

	// permCacheTTL 是兜底而非主要失效手段。
	//
	// ⚠️ 它存在的意义是「万一某次 DEL 没成功」——
	// ⛔ 不要把它调长到几小时然后指望 DEL：那等于把正确性押在一次
	// 网络操作上，而缓存失效是出了名的会失败的操作。
	permCacheTTL = 5 * time.Minute
)

// permissionCache 读权限 (优先走缓存) 与改权限后让缓存失效。cache 为 nil 时每次查库。
type permissionCache struct {
	repo  repository.PermissionRepository
	cache cache.Cache
}

// requireAdmin 检查 caller 是否具备人员管理权限。
//
// ⚠️ 这是【纵深防御的第二道】—— gateway 已经按权限门禁过一次。
// 保留它的理由: 门禁是按 URL 前缀配置的, 而配置会漏; 这一道按实际权限判,
// 漏不掉。
//
// ⛔ 读权限失败时【返回错误而不是拒绝也不是放行】:
//   - 当成"没有权限"会让一次 DB 故障看起来像一次越权尝试, 掩盖真实故障
//   - 当成"有权限"就是灾难
//
// 让错误如实冒泡, 由调用方决定怎么呈现。
func (s *permissionCache) requireAdmin(ctx context.Context, callerUserID binuuid.ID) error {
	perms, err := s.cachedPermissions(ctx, callerUserID)
	if err != nil {
		return err
	}
	if !permission.NewSet(perms).Has(permission.UserManage) {
		return ErrNotAdmin
	}
	return nil
}

// permCacheKey 某个代次下的权限数据 key。
func permCacheKey(userID binuuid.ID, gen string) string {
	return permCacheKeyPrefix + userID.String() + ":" + gen
}

func permGenKey(userID binuuid.ID) string {
	return permGenKeyPrefix + userID.String()
}

// permGeneration 读该用户当前的代次; 没有 (从没变更过权限, 或读失败) 时为 "0"。
func (s *permissionCache) permGeneration(ctx context.Context, userID binuuid.ID) string {
	if raw, hit := s.cache.Get(ctx, permGenKey(userID)); hit && len(raw) > 0 {
		return string(raw)
	}
	return "0"
}

// cachedPermissions 读权限，优先走缓存。
//
// ⚠️ 缓存不可用时【回源而不是报错】—— pkg/cache 的契约就是「任何内部错误
// 自行吞掉并降级」。缓存挂了应该变慢，不该变成不可用。
func (s *permissionCache) cachedPermissions(ctx context.Context, userID binuuid.ID) ([]string, error) {
	if s.cache == nil {
		return s.repo.ListByUserID(ctx, userID)
	}

	// ⚠️ 代次必须在读库【之前】读 —— 竞态安全全靠这个先后 (见文件头)
	key := permCacheKey(userID, s.permGeneration(ctx, userID))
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

	perms, err := s.repo.ListByUserID(ctx, userID)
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
func (s *permissionCache) invalidatePermissions(ctx context.Context, userID binuuid.ID) {
	if s.cache == nil {
		return
	}
	// ⭐ 换代是正确性所在: 此后的读者落到新代次的 key, 竞态里写回的旧值留在旧代次, 不再被读到。
	if _, err := s.cache.Incr(ctx, permGenKey(userID)); err != nil {
		slog.WarnContext(ctx, "权限缓存换代失败, 变更可能要等 TTL 才生效",
			"err", err, "user_id", userID.String(), "ttl", permCacheTTL)
	}
	// 再删掉该用户各代次的数据 (含改造前不带代次的旧 key) —— 只为腾地方, 不影响正确性。
	if _, err := s.cache.DeleteByPrefix(ctx, permCacheKeyPrefix+userID.String()); err != nil {
		slog.WarnContext(ctx, "权限缓存清理旧代次失败 (不影响正确性, 旧值等 TTL 过期)",
			"err", err, "user_id", userID.String())
	}
}
