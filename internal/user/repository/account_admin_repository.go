package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
	"github.com/bukahou/geass/pkg/permission"
)

// AccountAdminRepository 后台管理账号要的读写。写一律在 RunOperation 的事务里, 与操作记录同生共死。
type AccountAdminRepository struct{ db *gorm.DB }

func NewAccountAdminRepository(db *gorm.DB) *AccountAdminRepository {
	return &AccountAdminRepository{db: db}
}

// AccountBrief 认得出是谁的最少几项。Name 是显示名, 没设的给用户名。
type AccountBrief struct {
	ID        binuuid.ID
	Username  string
	Name      string
	AvatarURL string
}

// AccountRow 一个账号。⛔ 不含口令哈希, 只有「有没有」。
type AccountRow struct {
	AccountBrief  `gorm:"embedded"`
	Status        model.Status
	HasPassword   bool
	HasThirdParty bool
	LastLoginAt   *time.Time
	CreatedAt     time.Time
}

// accountBriefColumns 对应 AccountBrief (users 别名 u)。
const accountBriefColumns = "u.id, u.username, COALESCE(NULLIF(u.display_name,''), u.username) AS name, COALESCE(u.avatar_url,'') AS avatar_url"

const accountColumns = accountBriefColumns + `, u.status, u.password_hash IS NOT NULL AS has_password,
       EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id) AS has_third_party, u.last_login_at, u.created_at`

// AccountFilter 列哪些账号。
type AccountFilter int

const (
	AccountsAll        AccountFilter = iota
	AccountsPrivileged               // 有 listed 里任意一项权限
	AccountsBlocked                  // 不能登录
)

const (
	accountPrivileged = "EXISTS (SELECT 1 FROM user_permissions p WHERE p.user_id = u.id AND p.permission IN ? AND (p.expires_at IS NULL OR p.expires_at > ?))"
	accountBlocked    = "u.status <> ?"
)

// ListAccounts 一页账号: 最近登录的在前, 没登录过的在最后。listed = 后台列出来的权限。
func (r *AccountAdminRepository) ListAccounts(ctx context.Context, filter AccountFilter, listed []string, offset, limit int) ([]AccountRow, error) {
	where, args := "1=1", []any{}
	switch filter {
	case AccountsPrivileged:
		where, args = accountPrivileged, []any{listed, time.Now()}
	case AccountsBlocked:
		where, args = accountBlocked, []any{model.StatusActive}
	}
	var rows []AccountRow
	err := r.db.WithContext(ctx).Raw("SELECT "+accountColumns+" FROM users u WHERE "+where+
		" ORDER BY u.last_login_at IS NULL, u.last_login_at DESC, u.id LIMIT ? OFFSET ?", append(args, limit, offset)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询账号列表失败: %w", err)
	}
	return rows, nil
}

// AccountCounts 每种筛选各有几个账号。
type AccountCounts struct{ All, Privileged, Blocked int64 }

func (r *AccountAdminRepository) CountAccounts(ctx context.Context, listed []string) (AccountCounts, error) {
	var out AccountCounts
	err := r.db.WithContext(ctx).Raw("SELECT COUNT(*) AS `all`, COALESCE(SUM("+accountPrivileged+"),0) AS privileged, COALESCE(SUM("+accountBlocked+"),0) AS blocked FROM users u",
		listed, time.Now(), model.StatusActive).Scan(&out).Error
	if err != nil {
		return out, fmt.Errorf("统计账号数失败: %w", err)
	}
	return out, nil
}

// GetAccount 查不到给 nil。
func (r *AccountAdminRepository) GetAccount(ctx context.Context, id binuuid.ID) (*AccountRow, error) {
	var rows []AccountRow
	if err := r.db.WithContext(ctx).Raw("SELECT "+accountColumns+" FROM users u WHERE u.id = ?", id).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询账号失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// FindAccounts 用户名就是 name 的账号; 没有时给显示名是 name 的 (最多两个, 够判断有没有重复)。
func (r *AccountAdminRepository) FindAccounts(ctx context.Context, name string) ([]binuuid.ID, error) {
	for _, column := range []string{"username", "display_name"} {
		var ids []binuuid.ID
		if err := r.db.WithContext(ctx).Raw("SELECT id FROM users WHERE "+column+" = ? LIMIT 2", name).Scan(&ids).Error; err != nil {
			return nil, fmt.Errorf("按名字找账号失败: %w", err)
		}
		if len(ids) > 0 {
			return ids, nil
		}
	}
	return nil, nil
}

// CountDevices 每个账号登录中的设备数; 一台都没有的不在结果里。
func (r *AccountAdminRepository) CountDevices(ctx context.Context, ids []binuuid.ID) (map[string]int32, error) {
	return countLiveSessions(ctx, r.db, ids)
}

// AccountTx 一次账号操作的事务: 各个仓库都绑在它上面。
type AccountTx struct {
	Users       UserRepository
	Permissions PermissionRepository
	Sessions    localauth.SessionStore
	db          *gorm.DB
}

// RunOperation 在一个事务里改账号并记进操作记录, 规则见 operationlog.Run。
func (r *AccountAdminRepository) RunOperation(ctx context.Context, actor binuuid.ID, action string, apply func(tx *AccountTx, batch *operationlog.Batch) error) (operationlog.Batch, error) {
	return operationlog.Run(ctx, r.db, actor, action, func(db *gorm.DB, batch *operationlog.Batch) error {
		return apply(&AccountTx{Users: NewUserRepository(db), Permissions: NewPermissionRepository(db), Sessions: NewSessionStore(db), db: db}, batch)
	})
}

// LockedAccount 锁住之后读到的账号。
type LockedAccount struct {
	ID          binuuid.ID
	Username    string
	Status      model.Status
	Permissions permission.Set `gorm:"-"`
}

// LockAccounts 锁住这些账号并读出现在的状态与权限; 不存在的不在结果里。
//
// ⚠️ 改别人的人自己也要一起锁: 两个管理员同时互相撤权时, 后一个要看到自己已经不是管理员。
// ⚠️ 次序固定 (按编号), 两批有重叠时不互相等; 权限也用加锁读: TiDB 的普通读看到的是事务开始时的样子。
func (t *AccountTx) LockAccounts(ctx context.Context, ids ...binuuid.ID) (map[binuuid.ID]LockedAccount, error) {
	var rows []LockedAccount
	if err := t.db.WithContext(ctx).Raw("SELECT id, username, status FROM users WHERE id IN ? ORDER BY id FOR UPDATE", ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("锁住账号失败: %w", err)
	}
	var perms []model.Permission
	err := t.db.WithContext(ctx).Raw("SELECT user_id, permission FROM user_permissions WHERE user_id IN ? AND (expires_at IS NULL OR expires_at > ?) ORDER BY user_id, permission FOR UPDATE",
		ids, time.Now()).Scan(&perms).Error
	if err != nil {
		return nil, fmt.Errorf("读账号的权限失败: %w", err)
	}
	out := make(map[binuuid.ID]LockedAccount, len(rows))
	for _, row := range rows {
		row.Permissions = permission.Set{}
		for _, p := range perms {
			if p.UserID == row.ID {
				row.Permissions[p.Permission] = struct{}{}
			}
		}
		out[row.ID] = row
	}
	return out, nil
}

// LockedDevice 锁住之后读到的一台登录中的设备。
type LockedDevice struct {
	ID   int64
	Name string
}

// LockDevices 锁住这个账号登录中的设备。
func (t *AccountTx) LockDevices(ctx context.Context, userID binuuid.ID) ([]LockedDevice, error) {
	var rows []LockedDevice
	err := t.db.WithContext(ctx).Raw("SELECT id, COALESCE(device_info,'') AS name FROM user_sessions WHERE user_id = ? AND "+liveSession+" ORDER BY id FOR UPDATE", userID, time.Now()).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("锁住登录中的设备失败: %w", err)
	}
	return rows, nil
}

// LockFailure 锁住一条登录失败计数; 没有给零值。
func (t *AccountTx) LockFailure(ctx context.Context, table, key string) (localauth.FailureState, error) {
	var rows []failureRow
	if err := t.db.WithContext(ctx).Raw("SELECT * FROM `"+table+"` WHERE `key` = ? FOR UPDATE", key).Scan(&rows).Error; err != nil {
		return localauth.FailureState{}, fmt.Errorf("读取失败计数: %w", err)
	}
	if len(rows) == 0 {
		return localauth.FailureState{}, nil
	}
	return rows[0].state(), nil
}

// ResetFailure 清掉一条登录失败计数。
func (t *AccountTx) ResetFailure(ctx context.Context, table, key string) error {
	return NewFailureStore(t.db, table).Reset(ctx, key)
}
