package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// PermissionRepository 封装 user_permissions 表。
//
// ⚠️ 它【只读写事实】，不做任何判定 —— 判定在 permission.Set 里，那是个纯值类型。
// 分开的理由：判定可以被穷举单测，而存储要连库；混在一起会让
// 「`content:adult` 该不该命中」这种问题变成一个需要数据库才能回答的问题。
type PermissionRepository interface {
	// ListByUserID 返回该用户的全部权限。
	//
	// ⭐ 空集是【正常返回】，不是错误 —— 普通注册用户就没有任何权限。
	// ⛔ 调用方不得把空集解释成「读取失败」或「还没加载」。
	ListByUserID(ctx context.Context, userID binuuid.ID) ([]string, error)

	// Grant 授予一条权限。已存在时是幂等的。
	Grant(ctx context.Context, userID binuuid.ID, permission string, grantedBy *binuuid.ID) error

	// Revoke 撤销一条权限。不存在时返回 nil。
	Revoke(ctx context.Context, userID binuuid.ID, permission string) error

	// ListByUserIDs 批量查, 返回 user_id 字符串 → 权限列表。
	//
	// ⚠️ 存在的理由是避免列表接口的 N+1 —— 当前用户量个位数看不出差别,
	// 但 N+1 是那种"数据长起来才暴露、而那时改起来最贵"的问题。
	// ⭐ 结果里【没有】的用户就是没有权限, 调用方按空集处理。
	ListByUserIDs(ctx context.Context, userIDs []binuuid.ID) (map[string][]string, error)
}

type permissionRepository struct {
	db *gorm.DB
}

func NewPermissionRepository(db *gorm.DB) PermissionRepository {
	return &permissionRepository{db: db}
}

func (r *permissionRepository) ListByUserID(ctx context.Context, userID binuuid.ID) ([]string, error) {
	var perms []string
	err := r.db.WithContext(ctx).
		Model(&model.Permission{}).
		Where("user_id = ?", userID).
		// ⚠️ 过期权限不返回。expires_at 为 NULL 表示永不过期 ——
		// ⛔ 不要写成 `expires_at > NOW()`，那会把 NULL 一起排除掉
		// （NULL 与任何值比较都是 NULL，不是 true）。这是 SQL 里最经典的静默过滤。
		Where("expires_at IS NULL OR expires_at > ?", time.Now()).
		Pluck("permission", &perms).Error
	if err != nil {
		return nil, fmt.Errorf("查询用户权限失败: %w", err)
	}
	// ⭐ 返回空切片而不是 nil —— 两者在 JSON 里分别是 [] 和 null，
	// 而 null 会诱使前端写 `if (!permissions)` 这种把「没有权限」
	// 和「没拿到数据」合并的判断。
	if perms == nil {
		perms = []string{}
	}
	return perms, nil
}

func (r *permissionRepository) Grant(
	ctx context.Context, userID binuuid.ID, permission string, grantedBy *binuuid.ID,
) error {
	// ⚠️ 幂等靠数据库的主键冲突处理，⛔ 不是「先查有没有再决定插不插」——
	// 后者是 TOCTOU：两个并发授予会各插一次，其中一次报错。
	// 已有的那一行可能是过期的: 要一并清掉期限, 否则授予成功却不生效。
	sql := "INSERT INTO `user_permissions` (user_id, permission, granted_at, granted_by) " +
		"VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE granted_at = VALUES(granted_at), granted_by = VALUES(granted_by), expires_at = NULL"
	if err := r.db.WithContext(ctx).Exec(sql, userID, permission, time.Now(), grantedBy).Error; err != nil {
		return fmt.Errorf("授予权限失败: %w", err)
	}
	return nil
}

func (r *permissionRepository) Revoke(ctx context.Context, userID binuuid.ID, permission string) error {
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND permission = ?", userID, permission).
		Delete(&model.Permission{}).Error
	if err != nil {
		return fmt.Errorf("撤销权限失败: %w", err)
	}
	return nil
}

func (r *permissionRepository) ListByUserIDs(
	ctx context.Context, userIDs []binuuid.ID,
) (map[string][]string, error) {
	out := make(map[string][]string, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []model.Permission
	err := r.db.WithContext(ctx).
		Where("user_id IN ?", userIDs).
		Where("expires_at IS NULL OR expires_at > ?", time.Now()).
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("批量查询用户权限失败: %w", err)
	}
	for _, row := range rows {
		k := row.UserID.String()
		out[k] = append(out[k], row.Permission)
	}
	return out, nil
}
